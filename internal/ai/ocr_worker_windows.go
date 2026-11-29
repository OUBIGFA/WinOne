//go:build windows

package ai

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

type ocrWorker struct {
	process      *aiProcess
	output       *bufio.Scanner
	preparedOnce atomic.Bool
}

// LocalOCR owns one serialized OCR worker for the Host. An enabled local OCR
// module keeps model sessions ready; ad-hoc callers retain the bounded idle
// lifetime. No screenshot or recognized text is retained while waiting.
// A cancelled request kills its worker; a waiting request cannot kill another.
type LocalOCR struct {
	lifetime     context.Context
	runtime      Translator
	gate         chan struct{}
	worker       *ocrWorker
	idle         *time.Timer
	generation   uint64
	idleTimeout  time.Duration
	standby      atomic.Bool
	managed      atomic.Bool // A disabled managed module must not keep an ad-hoc idle lease.
	ready        atomic.Bool
	processID    atomic.Int64
	lastRecovery time.Time // Protected by gate; bounds repeated crash recovery.
	// Observe receives bounded timing events: "ocr.ready" once per worker and
	// "ocr.timing" per recognition. Messages hold sizes, durations and the
	// device, never image bytes or recognized text. Set before first use.
	Observe func(event, message string)
}

func NewLocalOCR(lifetime context.Context, runtime Translator) *LocalOCR {
	s := &LocalOCR{lifetime: lifetime, runtime: runtime, gate: make(chan struct{}, 1), idleTimeout: time.Minute}
	context.AfterFunc(lifetime, func() {
		s.gate <- struct{}{}
		defer func() { <-s.gate }()
		s.retire()
	})
	return s
}

// Status is a read-only readiness signal; observing it never starts a worker.
// It lets diagnostics distinguish background initialization from first-use work.
func (s *LocalOCR) Status() (ready bool, pid int) {
	return s.lifetime.Err() == nil && s.ready.Load(), int(s.processID.Load())
}

// SetStandby publishes intent before scheduling work, so a late warmup cannot
// resurrect a disabled module. Completion is buffered; callers may observe it
// without making the settings or startup thread wait for model initialization.
func (s *LocalOCR) SetStandby(enabled bool) <-chan error {
	s.managed.Store(true)
	previous := s.standby.Swap(enabled)
	done := make(chan error, 1)
	if enabled && previous {
		done <- nil
		return done
	}
	go func() {
		if enabled {
			done <- s.Prepare(s.lifetime)
			return
		}
		select {
		case s.gate <- struct{}{}:
			defer func() { <-s.gate }()
			if !s.standby.Load() {
				s.retire()
			}
			done <- nil
		case <-s.lifetime.Done():
			done <- s.lifetime.Err()
		}
	}()
	return done
}

// Prepare runs a tiny generated-image inference, including both lazy model
// sessions. Calling it again after resume faults their pages back in without
// reading the desktop, clipboard, credentials or any user's image.
func (s *LocalOCR) Prepare(ctx context.Context) error {
	_, err := s.exchange(ctx, nil, true)
	return err
}

// Background maintenance must neither wait behind an active recognition nor
// queue another inference for it to finish. The gate is also the ownership
// boundary used by disable, cancellation and worker replacement.
func (s *LocalOCR) PrepareIfIdle(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	select {
	case s.gate <- struct{}{}:
		defer func() { <-s.gate }()
		_, err := s.exchangeLocked(ctx, nil, true)
		return err
	default:
		return nil
	}
}

// retire is called with gate held. The Job Object also covers abrupt Host exit;
// waiting here reaps the process before another worker can replace it.
func (s *LocalOCR) retire() {
	s.ready.Store(false)
	s.processID.Store(0)
	if s.idle != nil {
		s.idle.Stop()
		s.idle = nil
	}
	if s.worker == nil {
		return
	}
	p := s.worker.process
	s.worker = nil
	p.input.Close()
	p.closeJob()
	<-p.finished
}

func (s *LocalOCR) start() error {
	if s.worker != nil {
		select {
		case <-s.worker.process.finished:
			s.retire()
		default:
			return nil
		}
	}
	t := s.runtime
	root := filepath.Clean(filepath.Join(filepath.Dir(t.Executable), "..", "..", "capture", "Ocr"))
	executable := filepath.Join(root, "..", "WinOne.Ocr.exe")
	for _, path := range []string{executable, filepath.Join(root, "rapidocrlite.dll")} {
		if info, err := os.Stat(path); err != nil || info.IsDir() {
			return errors.New("OCR 文件缺失，请修复安装")
		}
	}
	cmd := exec.CommandContext(s.lifetime, executable, "--ocr-worker", root, "--serve")
	cmd.Dir = root
	cmd.Env = isolatedEnvironment(t.DataDirectory)
	p, err := startOwnedProcess(s.lifetime, cmd, nil)
	if err != nil {
		return errors.New("OCR 无法启动，请修复安装")
	}
	output := bufio.NewScanner(p.output)
	output.Buffer(make([]byte, 4096), 64*1024*1024)
	worker := &ocrWorker{process: p, output: output}
	s.worker = worker
	s.processID.Store(int64(p.cmd.Process.Pid))
	go func() {
		_ = p.cmd.Wait()
		s.ready.Store(false)
		s.processID.Store(0)
		p.closeJob()
		close(p.finished)
		if worker.preparedOnce.Load() {
			s.recoverAfterExit(worker)
		}
	}()
	return nil
}

// Reuse the existing process-exit watcher, without another polling timer.
// Intentional disable/Host exit cannot restart it. A prepared worker gets one
// immediate recovery; repeated failures fall back to the Host's maintenance
// interval rather than forming a process-start loop.
func (s *LocalOCR) recoverAfterExit(exited *ocrWorker) {
	ctx, cancel := context.WithTimeout(s.lifetime, 60*time.Second)
	defer cancel()
	select {
	case s.gate <- struct{}{}:
		defer func() { <-s.gate }()
	case <-ctx.Done():
		return
	}
	if !s.standby.Load() || ctx.Err() != nil || s.worker != nil && s.worker != exited || time.Since(s.lastRecovery) < 30*time.Second {
		return
	}
	s.lastRecovery = time.Now()
	if _, err := s.exchangeLocked(ctx, nil, true); err != nil && s.lifetime.Err() == nil {
		fmt.Fprintln(os.Stderr, "OCR 后台恢复：", err)
	}
}

// pngSize reads the IHDR dimensions for the timing log without decoding.
func pngSize(image []byte) string {
	if len(image) < 24 || string(image[1:4]) != "PNG" || string(image[12:16]) != "IHDR" {
		return "unknown"
	}
	return fmt.Sprintf("%dx%d", binary.BigEndian.Uint32(image[16:20]), binary.BigEndian.Uint32(image[20:24]))
}

func (s *LocalOCR) Recognize(ctx context.Context, image []byte) (string, error) {
	return s.exchange(ctx, image, false)
}

// Layout and plain text share the same prepared model and cancellation gate.
// The high frame bit selects geometry; the remaining bits keep the PNG length.
func (s *LocalOCR) RecognizeLayout(ctx context.Context, image []byte) (string, error) {
	return s.exchange(ctx, image, false, ocrLayout)
}

type ocrOutput uint8

const (
	ocrText ocrOutput = iota
	ocrLayout
	ocrFragment
)

// A blank fragment is valid inside an ordered collection. Real worker errors
// still fail the batch and leave its images available for correction/retry.
func (s *LocalOCR) RecognizeFragment(ctx context.Context, image []byte) (string, error) {
	return s.exchange(ctx, image, false, ocrFragment)
}

func (s *LocalOCR) exchange(ctx context.Context, image []byte, prepare bool, output ...ocrOutput) (string, error) {
	if !prepare && (len(image) == 0 || len(image) > 32<<20) {
		return "", errors.New("OCR 图片为空或过大")
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	select {
	case s.gate <- struct{}{}:
	case <-ctx.Done():
		return "", ctx.Err()
	case <-s.lifetime.Done():
		return "", s.lifetime.Err()
	}
	defer func() { <-s.gate }()
	return s.exchangeLocked(ctx, image, prepare, output...)
}

func (s *LocalOCR) exchangeLocked(ctx context.Context, image []byte, prepare bool, output ...ocrOutput) (string, error) {
	mode := ocrText
	if len(output) > 0 {
		mode = output[0]
	}
	wantLayout := mode == ocrLayout
	if !filepath.IsAbs(s.runtime.Executable) || !filepath.IsAbs(s.runtime.DataDirectory) {
		return "", errors.New("OCR 运行路径无效")
	}
	if err := s.lifetime.Err(); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if prepare && !s.standby.Load() {
		return "", nil
	}
	if s.idle != nil {
		s.idle.Stop()
		s.idle = nil
	}
	s.generation++
	started := time.Now()
	if err := s.start(); err != nil {
		return "", err
	}
	worker, generation := s.worker, s.generation
	// Each timer carries the lease it was created for. A timer already firing
	// when the next request starts must not retire that newly active request.
	defer func() {
		if s.worker != worker || s.standby.Load() {
			return
		}
		if s.managed.Load() {
			// A result captured before disabling may finish after the stop job.
			// Let it finish, then release; never re-arm a minute of residency.
			s.retire()
			return
		}
		s.idle = time.AfterFunc(s.idleTimeout, func() {
			s.gate <- struct{}{}
			defer func() { <-s.gate }()
			if s.worker == worker && s.generation == generation && !s.standby.Load() {
				s.retire()
			}
		})
	}()
	cancelled := make(chan struct{})
	stopCancellation := context.AfterFunc(ctx, func() { worker.process.closeJob(); close(cancelled) })
	var header [4]byte
	length := uint32(len(image))
	if wantLayout {
		length |= 1 << 31
	}
	binary.LittleEndian.PutUint32(header[:], length)
	_, err := worker.process.input.Write(header[:])
	if err == nil {
		_, err = worker.process.input.Write(image)
	}
	read := err == nil && worker.output.Scan()
	// Do not hand the worker to the next request while its predecessor's
	// cancellation callback may still be closing that same process.
	if !stopCancellation() {
		<-cancelled
	}
	if failure := ctx.Err(); failure != nil {
		s.retire()
		return "", failure
	}
	if failure := s.lifetime.Err(); failure != nil {
		s.retire()
		return "", failure
	}
	if !read {
		s.retire()
		return "", errors.New("OCR 响应无法读取或过大，请重试")
	}
	var result struct {
		Text     *string         `json:"text"`
		Layout   json.RawMessage `json:"layout"`
		Prepared bool            `json:"prepared"`
		Device   string          `json:"device"`
		Error    string          `json:"error"`
	}
	if json.Unmarshal(worker.output.Bytes(), &result) != nil || result.Error == "" && (prepare && !result.Prepared || !prepare && !wantLayout && result.Text == nil || wantLayout && len(result.Layout) == 0) {
		s.retire()
		return "", errors.New("OCR 响应无效，请重试")
	}
	if result.Error != "" {
		if prepare {
			s.retire()
			return "", errors.New("OCR 预热失败，请修复安装或重试")
		}
		return "", errors.New("OCR 识别失败，请重试")
	}
	elapsed := float64(time.Since(started).Microseconds()) / 1000
	if s.Observe != nil {
		// Idle maintenance prepares every 30 s; only a worker's first
		// readiness is worth a log line. It includes process and model start.
		if !prepare {
			s.Observe("ocr.timing", fmt.Sprintf("device=%s size=%s bytes=%d ms=%.0f", result.Device, pngSize(image), len(image), elapsed))
		} else if !worker.preparedOnce.Load() {
			s.Observe("ocr.ready", fmt.Sprintf("device=%s ms=%.0f", result.Device, elapsed))
		}
	}
	worker.preparedOnce.Store(true)
	s.ready.Store(true)
	if prepare {
		return "", nil
	}
	if wantLayout {
		return string(result.Layout), nil
	}
	if strings.TrimSpace(*result.Text) == "" && mode != ocrFragment {
		return "", errors.New("未识别到文字，请重新选择区域")
	}
	return *result.Text, nil
}
