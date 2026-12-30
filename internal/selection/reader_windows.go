//go:build windows

package selection

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

type Selection struct {
	Status     string       `json:"status"`
	Text       string       `json:"text,omitempty"`
	Rectangles [][4]float64 `json:"rectangles,omitempty"`
}

var readerSlot = make(chan struct{}, 1)

// ReadSelection isolates potentially unresponsive accessibility providers in a
// one-shot process. Its input is withheld until kill-on-close ownership is set.
const defaultReaderTimeout = 1500 * time.Millisecond

// foregroundSettleBudget covers the short gap between a low-level hook
// observing mouse-up in an inactive window and Windows completing foreground
// activation + selection commit in that target thread.
const foregroundSettleBudget = 120 * time.Millisecond

// ReaderClient keeps one warm UIA reader process inside a Job Object while the
// selection module is enabled. Cold process creation + COM/UIA proxy startup
// are paid once instead of on every gesture; timeouts or cancellations kill
// the job and lazily respawn a clean worker on the next request.
type ReaderClient struct {
	executable string
	mu         sync.Mutex
	closed     bool
	worker     *readerWorker
}

type readerWorker struct {
	cmd    *exec.Cmd
	job    windows.Handle
	stdin  io.WriteCloser
	stdout *bufio.Reader
	done   chan struct{}
}

func NewReaderClient(executable string) *ReaderClient {
	return &ReaderClient{executable: executable}
}

func (c *ReaderClient) Close() error {
	c.mu.Lock()
	c.closed = true
	worker := c.worker
	c.worker = nil
	c.mu.Unlock()
	if worker != nil {
		worker.terminate()
	}
	return nil
}

// Wake asks an idle reader to initialize the accessibility tree on mouse-down,
// before the user finishes dragging.
func (c *ReaderClient) Wake(ctx context.Context, window uintptr, pid uint32, point [2]int32) {
	if c == nil || window == 0 || pid == 0 {
		return
	}
	select {
	case readerSlot <- struct{}{}:
		defer func() { <-readerSlot }()
	default:
		return
	}
	wakeCtx, cancel := context.WithTimeout(ctx, 180*time.Millisecond)
	defer cancel()
	_, _ = c.queryWorker(wakeCtx, map[string]any{
		"window": uint64(window),
		"pid":    pid,
		"point":  point,
		"wake":   true,
	})
}

func (c *ReaderClient) ReadSelection(ctx context.Context, event Event) (Selection, error) {
	return c.readSelection(ctx, event, defaultReaderTimeout)
}

func (c *ReaderClient) readSelection(ctx context.Context, event Event, timeout time.Duration) (Selection, error) {
	if !filepath.IsAbs(c.executable) {
		return Selection{}, errors.New("划词读取程序路径无效")
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if !waitForSourceForeground(ctx, event, foregroundSettleBudget) {
		if ctx.Err() != nil {
			return Selection{}, ctx.Err()
		}
		return Selection{Status: "stale"}, nil
	}
	select {
	case readerSlot <- struct{}{}:
		defer func() { <-readerSlot }()
	case <-ctx.Done():
		return Selection{}, ctx.Err()
	}
	result, err := c.querySelection(ctx, event)
	if err != nil {
		return Selection{}, err
	}
	return finalizeSelection(ctx, event, result)
}

func (c *ReaderClient) querySelection(ctx context.Context, event Event) (Selection, error) {
	request := buildReaderRequest(event)
	result, err := c.queryWithRetry(ctx, request)
	if err != nil || event.Keyboard || event.Kind == "manual" {
		return result, err
	}
	// The hook can beat WM_LBUTTONUP or the first accessible text snapshot.
	// Give a text drag the same single read-only retry as an empty selection.
	// Only the latest response may authorize a clipboard operation.
	if result.Status == "empty" || result.Status == "copyable" && event.Drag && event.TextCursor {
		if !sleepContext(ctx, 25*time.Millisecond) {
			return Selection{}, ctx.Err()
		}
		return c.queryWithRetry(ctx, request)
	}
	return result, nil
}

func (c *ReaderClient) queryWithRetry(ctx context.Context, request map[string]any) (Selection, error) {
	result, err := c.queryWorker(ctx, request)
	if err == nil || ctx.Err() != nil {
		return result, err
	}
	// If a previously warm worker died between gestures (e.g. broken pipe /
	// crashed provider), transparently respawn once and retry.
	return c.queryWorker(ctx, request)
}

func (c *ReaderClient) ensureWorker() (*readerWorker, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil, context.Canceled
	}
	if c.worker != nil {
		select {
		case <-c.worker.done:
			c.worker.cleanup()
			c.worker = nil
		default:
			return c.worker, nil
		}
	}
	worker, err := startReaderWorker(c.executable)
	if err != nil {
		return nil, err
	}
	c.worker = worker
	return worker, nil
}

func (c *ReaderClient) dropWorker(target *readerWorker) {
	c.mu.Lock()
	if c.worker == target {
		c.worker = nil
	}
	c.mu.Unlock()
	target.terminate()
}

func (c *ReaderClient) queryWorker(ctx context.Context, request map[string]any) (Selection, error) {
	worker, err := c.ensureWorker()
	if err != nil {
		return Selection{}, err
	}
	payload, err := json.Marshal(request)
	if err != nil {
		return Selection{}, err
	}
	payload = append(payload, '\n')
	done := make(chan struct{})
	cancellationDone := make(chan struct{})
	defer func() { close(done); <-cancellationDone }()
	go func() {
		defer close(cancellationDone)
		select {
		case <-ctx.Done():
			c.dropWorker(worker)
		case <-done:
		}
	}()
	if _, err := worker.stdin.Write(payload); err != nil {
		c.dropWorker(worker)
		if ctx.Err() != nil {
			return Selection{}, ctx.Err()
		}
		return Selection{}, err
	}
	line, err := readBoundedLine(worker.stdout, 1<<20)
	if err != nil {
		c.dropWorker(worker)
		if ctx.Err() != nil {
			return Selection{}, ctx.Err()
		}
		return Selection{}, errors.New("划词读取响应无效")
	}
	if ctx.Err() != nil {
		return Selection{}, ctx.Err()
	}
	return parseSelectionReply(line)
}

func startReaderWorker(executable string) (*readerWorker, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		windows.CloseHandle(job)
		return nil, err
	}
	cmd := exec.Command(executable, "--session")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		windows.CloseHandle(job)
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		stdin.Close()
		windows.CloseHandle(job)
		return nil, err
	}
	cmd.Stderr = io.Discard
	if os.Getenv("WINONE_SELECTION_DIAGNOSTICS") == "1" {
		cmd.Stderr = os.Stderr
	}
	if err = cmd.Start(); err != nil {
		stdin.Close()
		windows.CloseHandle(job)
		return nil, err
	}
	handle, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
	if err == nil {
		err = windows.AssignProcessToJobObject(job, handle)
		windows.CloseHandle(handle)
	}
	if err != nil {
		cmd.Process.Kill()
		cmd.Wait()
		stdin.Close()
		windows.CloseHandle(job)
		return nil, err
	}
	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(done)
	}()
	return &readerWorker{
		cmd:    cmd,
		job:    job,
		stdin:  stdin,
		stdout: bufio.NewReaderSize(stdout, 64*1024),
		done:   done,
	}, nil
}

func (w *readerWorker) terminate() {
	if w == nil {
		return
	}
	_ = w.stdin.Close()
	if w.job != 0 {
		_ = windows.TerminateJobObject(w.job, 1)
	}
	<-w.done
	w.cleanup()
}

func (w *readerWorker) cleanup() {
	if w.job != 0 {
		_ = windows.CloseHandle(w.job)
		w.job = 0
	}
}

func readBoundedLine(reader *bufio.Reader, limit int) ([]byte, error) {
	var data []byte
	for {
		chunk, isPrefix, err := reader.ReadLine()
		if err != nil {
			return nil, err
		}
		if len(data)+len(chunk) > limit {
			return nil, errors.New("划词读取响应过长")
		}
		data = append(data, chunk...)
		if !isPrefix {
			return data, nil
		}
	}
}

func sleepContext(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// waitForSourceForeground gives Windows a short window to finish activating a
// freshly clicked background window when the low-level mouse hook saw mouse-up
// before the target application processed activation.
func waitForSourceForeground(ctx context.Context, event Event, budget time.Duration) bool {
	return waitForForegroundMatch(ctx, event.Window, event.ProcessID, budget, Foreground)
}

func waitForForegroundMatch(ctx context.Context, window uintptr, pid uint32, budget time.Duration, sample func() (uintptr, uint32)) bool {
	if window == 0 || pid == 0 {
		return false
	}
	currentWindow, currentPID := sample()
	if currentWindow == window && currentPID == pid {
		return true
	}
	if budget <= 0 {
		return false
	}
	deadline := time.Now().Add(budget)
	ticker := time.NewTicker(4 * time.Millisecond)
	defer ticker.Stop()
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return false
		case <-ticker.C:
			currentWindow, currentPID = sample()
			if currentWindow == window && currentPID == pid {
				return true
			}
		}
	}
	return false
}

func buildReaderRequest(event Event) map[string]any {
	request := map[string]any{"window": uint64(event.Window), "pid": event.ProcessID}
	if event.Kind == "manual" {
		request["manual"] = true
	}
	if event.SelectAll {
		request["select_all"] = true
	}
	if !event.Keyboard {
		request["point"] = event.Point
		if event.OriginValid {
			request["origin"] = event.Origin
			if event.Drag {
				request["drag"] = true
			}
		}
		if event.CursorSampled {
			request["cursor_sampled"] = true
			if event.TextCursor {
				request["text_cursor"] = true
			}
			if event.StandardCursor {
				request["standard_cursor"] = true
			}
		}
	}
	return request
}

func parseSelectionReply(data []byte) (Selection, error) {
	var result Selection
	if json.Unmarshal(data, &result) != nil || len(result.Text) > 65536 || len(result.Rectangles) > 4096 {
		return Selection{}, errors.New("划词读取响应无效")
	}
	switch result.Status {
	case "selected":
		if result.Text == "" {
			return Selection{}, errors.New("划词读取返回空内容")
		}
	case "empty", "non_text", "sensitive", "stale", "unsupported", "unrelated", "too_large", "unavailable", "copyable", "woken":
		if result.Text != "" {
			return Selection{}, errors.New("划词读取响应无效")
		}
	default:
		return Selection{}, errors.New("划词读取状态无效")
	}
	return result, nil
}

func finalizeSelection(ctx context.Context, event Event, result Selection) (Selection, error) {
	// Opt-in diagnostics expose the outcome only, never the selected text.
	if os.Getenv("WINONE_SELECTION_DIAGNOSTICS") == "1" {
		fmt.Fprintf(os.Stderr, "selection response: status=%s\n", result.Status)
	}
	if result.Status == "copyable" {
		if !allowCompatibilityCopy(event) {
			return Selection{Status: "unsupported"}, nil
		}
		result, err := copySelection(ctx, event)
		if os.Getenv("WINONE_SELECTION_DIAGNOSTICS") == "1" {
			fmt.Fprintf(os.Stderr, "selection compatibility: status=%s cancelled=%v error=%v\n", result.Status, ctx.Err() != nil, err)
		}
		if err == nil && ctx.Err() != nil {
			return Selection{}, ctx.Err()
		}
		return result, err
	}
	return result, nil
}

func allowCompatibilityCopy(event Event) bool {
	if event.Kind == "manual" {
		return true
	}
	if event.Kind != "selection" || event.SelectAll {
		return false
	}
	if !event.Keyboard && event.CursorSampled && !event.TextCursor && !event.StandardCursor {
		return false
	}
	return true
}

func ReadSelection(ctx context.Context, executable string, event Event) (Selection, error) {
	return readSelection(ctx, executable, event, defaultReaderTimeout)
}

func readSelection(ctx context.Context, executable string, event Event, timeout time.Duration) (Selection, error) {
	if !filepath.IsAbs(executable) {
		return Selection{}, errors.New("划词读取程序路径无效")
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	// Rapid keyboard selection replaces pending work without accumulating
	// accessibility processes. Waiting for the slot is part of the deadline.
	select {
	case readerSlot <- struct{}{}:
		defer func() { <-readerSlot }()
	case <-ctx.Done():
		return Selection{}, ctx.Err()
	}
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return Selection{}, err
	}
	defer windows.CloseHandle(job)
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		return Selection{}, err
	}
	cmd := exec.CommandContext(ctx, executable)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	input, err := cmd.StdinPipe()
	if err != nil {
		return Selection{}, err
	}
	defer input.Close()
	output, err := cmd.StdoutPipe()
	if err != nil {
		return Selection{}, err
	}
	cmd.Stderr = io.Discard
	if os.Getenv("WINONE_SELECTION_DIAGNOSTICS") == "1" {
		cmd.Stderr = os.Stderr
	}
	if err = cmd.Start(); err != nil {
		return Selection{}, err
	}
	// Cancellation closes the job, covering children even if COM never returns.
	done := make(chan struct{})
	cancellationDone := make(chan struct{})
	defer func() { close(done); <-cancellationDone }()
	go func() {
		defer close(cancellationDone)
		select {
		case <-ctx.Done():
			windows.TerminateJobObject(job, 1)
		case <-done:
		}
	}()
	handle, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
	if err == nil {
		err = windows.AssignProcessToJobObject(job, handle)
		windows.CloseHandle(handle)
	}
	if err != nil {
		cmd.Process.Kill()
		cmd.Wait()
		return Selection{}, err
	}
	request := buildReaderRequest(event)
	if err = json.NewEncoder(input).Encode(request); err != nil {
		cmd.Process.Kill()
		cmd.Wait()
		return Selection{}, err
	}
	input.Close()
	data, readErr := io.ReadAll(io.LimitReader(output, (1<<20)+1))
	if readErr != nil || len(data) > 1<<20 {
		cmd.Process.Kill()
		cmd.Wait()
		return Selection{}, errors.New("划词读取响应无效")
	}
	err = cmd.Wait()
	if ctx.Err() != nil {
		return Selection{}, ctx.Err()
	}
	if err != nil {
		return Selection{}, err
	}
	result, err := parseSelectionReply(data)
	if err != nil {
		return Selection{}, err
	}
	return finalizeSelection(ctx, event, result)
}
