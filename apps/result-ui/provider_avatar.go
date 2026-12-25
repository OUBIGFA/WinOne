package resultui

import (
	"bytes"
	"errors"
	"image"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"winone/internal/ai"
)

type providerAvatar struct {
	bitmap  *ui.Bitmap
	svg     *ui.SVG
	loading bool
	error   string
	bytes   int
	used    uint64
}

// A failed transfer is retryable after an explicit services refresh. Positive
// entries are immutable content hashes and never substitute another picture.
func (p *Panel) retryProviderAvatars() {
	for name, entry := range p.avatars {
		if !entry.loading && entry.error != "" {
			delete(p.avatars, name)
		}
	}
}

// Artwork follows current provider preferences. Preserve the historical name
// and model while avoiding a stale request-time icon after an avatar change.
func (p *Panel) messageProviderIcon(message *Message) string {
	if message.Provider != "" {
		if provider, ok := p.Configuration.Provider(message.Provider); ok {
			return provider.DisplayIcon()
		}
	}
	return message.ProviderIcon
}

// Decode with the shared native image loader (including photo orientation);
// icon files use the local decoder (ico.go), bounded before it allocates.
func decodeProviderAvatar(data []byte) (avatar *providerAvatar, err error) {
	invalid := errors.New("头像图片无法解码，请重新选择图片")
	if len(data) == 0 || len(data) > ai.MaxAvatarBytes {
		return nil, invalid
	}
	if bytes.Contains(bytes.ToLower(data[:min(1024, len(data))]), []byte("<svg")) {
		svg, err := ui.ParseSVG(data)
		if err != nil {
			return nil, invalid
		}
		return &providerAvatar{svg: svg, bytes: len(data)}, nil
	}
	if len(data) >= 4 && bytes.Equal(data[:4], []byte{0, 0, 1, 0}) {
		picture, err := icoImage(data)
		if err != nil {
			return nil, invalid
		}
		bitmap := ui.NewBitmap(picture)
		w, h := bitmap.Size()
		return &providerAvatar{bitmap: bitmap, bytes: w * h * 4}, nil
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width <= 0 || config.Height <= 0 || config.Width > 4096 || config.Height > 4096 || int64(config.Width)*int64(config.Height) > 16_000_000 {
		return nil, invalid
	}
	bitmap, err := ui.DecodeBitmap(data)
	if err != nil {
		return nil, invalid
	}
	w, h := bitmap.Size()
	return &providerAvatar{bitmap: bitmap, bytes: w * h * 4}, nil
}

func (p *Panel) providerImage(t *ui.Theme, name string, size float32) ui.Element {
	if !ai.IsStoredAvatar(name) {
		return providerImage(t, name, size)
	}
	if p.avatars == nil {
		p.avatars = map[string]*providerAvatar{}
	}
	entry := p.avatars[name]
	if entry == nil {
		entry = &providerAvatar{loading: true}
		p.avatars[name] = entry
		if p.Actions.loadAvatar == nil {
			entry.loading = false
			entry.error = p.T("头像服务不可用", "Avatar service unavailable")
		} else {
			p.Actions.loadAvatar(name, func(value *providerAvatar, err error) {
				if p.avatars[name] != entry {
					return
				}
				if err != nil {
					entry.loading = false
					entry.error = err.Error()
					return
				}
				*entry = *value
				// Pictures are read once, separately from streamed text. Bound the
				// native cache and evict the least recently displayed old picture.
				for {
					total := 0
					oldestName := ""
					var oldest *providerAvatar
					for key, item := range p.avatars {
						total += item.bytes
						if key != name && !item.loading && (oldest == nil || item.used < oldest.used) {
							oldestName = key
							oldest = item
						}
					}
					if (total <= 64<<20 && len(p.avatars) <= 64) || oldest == nil {
						break
					}
					delete(p.avatars, oldestName)
				}
			})
		}
	}
	p.avatarClock++
	entry.used = p.avatarClock

	if entry.bitmap != nil {
		return ui.Image(entry.bitmap).Fit(ui.Contain).Style(s.Width(size), s.Height(size), s.NoShrink(true)).Role(ui.RoleNone)
	}

	if entry.svg != nil {
		// Standalone SVG images use black as their default currentColor, just
		// like the same image in an HTML img. The app theme must not tint it.
		return ui.Image(entry.svg).Fit(ui.Contain).Style(s.Width(size), s.Height(size), s.NoShrink(true), s.TextColor(s.Hex("#000000"))).Role(ui.RoleNone)
	}
	element := providerImage(t, "service", size)
	if entry.error != "" {
		element.Description(entry.error)
	}
	return element
}
