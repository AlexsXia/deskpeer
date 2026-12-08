package uibridge

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"sync"

	"github.com/egoist/mygo/ui"
)

var agentImageBitmapCache sync.Map

// DecodeCachedImageBitmap decodes PNG/JPEG/GIF attachment or artifact bytes into
// a cached MyGo bitmap so UI frames never re-decode image payloads on every redraw.
func DecodeCachedImageBitmap(cacheKey string, data []byte) *ui.Bitmap {
	if len(data) == 0 {
		return nil
	}
	key := fmt.Sprintf("%s:%d", cacheKey, len(data))
	if cached, ok := agentImageBitmapCache.Load(key); ok {
		if bmp, ok := cached.(*ui.Bitmap); ok {
			return bmp
		}
		return nil
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		agentImageBitmapCache.Store(key, (*ui.Bitmap)(nil))
		return nil
	}
	bmp := ui.NewBitmap(img)
	agentImageBitmapCache.Store(key, bmp)
	return bmp
}
