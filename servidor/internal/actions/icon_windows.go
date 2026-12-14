package actions

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	gdi32                   = windows.NewLazySystemDLL("gdi32.dll")
	procPrivateExtractIcons = user32.NewProc("PrivateExtractIconsW")
	procGetIconInfo         = user32.NewProc("GetIconInfo")
	procDestroyIcon         = user32.NewProc("DestroyIcon")
	procGetDC               = user32.NewProc("GetDC")
	procReleaseDC           = user32.NewProc("ReleaseDC")
	procGetDIBits           = gdi32.NewProc("GetDIBits")
	procDeleteObject        = gdi32.NewProc("DeleteObject")
)

type iconInfo struct {
	IsIcon             int32
	XHotspot, YHotspot uint32
	Mask, Color        uintptr
}

type bitmapInfo struct {
	Size                   uint32
	Width, Height          int32
	Planes, BitCount       uint16
	Compression, SizeImage uint32
	XPels, YPels           int32
	ClrUsed, ClrImportant  uint32
	_                      [3]uint32 // espaço da tabela de cores
}

// loadAppIcon extrai o primeiro ícone do executável.
func loadAppIcon(e AppEntry) []byte {
	if e.AUMID != "" {
		return packagedIcon(e.AUMID)
	}
	if len(e.Argv) == 0 {
		return nil
	}
	path, err := windows.UTF16PtrFromString(e.Argv[0])
	if err != nil {
		return nil
	}
	var icon uintptr
	n, _, _ := procPrivateExtractIcons.Call(uintptr(unsafe.Pointer(path)), 0, iconSize, iconSize,
		uintptr(unsafe.Pointer(&icon)), 0, 1, 0)
	if n == 0 || n == ^uintptr(0) || n == 0xFFFFFFFF || icon == 0 {
		return nil
	}
	defer procDestroyIcon.Call(icon)
	return iconToPNG(icon)
}

func iconToPNG(icon uintptr) []byte {
	var info iconInfo
	if r, _, _ := procGetIconInfo.Call(icon, uintptr(unsafe.Pointer(&info))); r == 0 {
		return nil
	}
	defer procDeleteObject.Call(info.Mask)
	defer procDeleteObject.Call(info.Color)
	color := dibits(info.Color, iconSize, iconSize)
	return bgraToPNG(color, dibits(info.Mask, iconSize, iconSize), iconSize, iconSize)
}

// dibits lê um bitmap como BGRA 32 bits, de cima para baixo.
func dibits(bitmap uintptr, w, h int) []byte {
	if bitmap == 0 {
		return nil
	}
	dc, _, _ := procGetDC.Call(0)
	defer procReleaseDC.Call(0, dc)
	bi := bitmapInfo{Size: 40, Width: int32(w), Height: -int32(h), Planes: 1, BitCount: 32}
	buf := make([]byte, w*h*4)
	r, _, _ := procGetDIBits.Call(dc, bitmap, 0, uintptr(h),
		uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&bi)), 0)
	if r == 0 {
		return nil
	}
	return buf
}
