package media

import (
	"bytes"
	"encoding/binary"
	"errors"
)

func WAVDuration(body []byte) (float64, error) {
	if len(body) < 44 || !bytes.Equal(body[:4], []byte("RIFF")) || !bytes.Equal(body[8:12], []byte("WAVE")) || uint64(binary.LittleEndian.Uint32(body[4:8]))+8 != uint64(len(body)) {
		return 0, errors.New("WAV 文件头或长度无效")
	}
	var rate, alignment uint32
	var dataBytes uint64
	for offset := 12; offset < len(body); {
		if offset+8 > len(body) {
			return 0, errors.New("WAV 数据块不完整")
		}
		size := uint64(binary.LittleEndian.Uint32(body[offset+4 : offset+8]))
		end := uint64(offset) + 8 + size
		if end > uint64(len(body)) {
			return 0, errors.New("WAV 数据块长度无效")
		}
		chunk := body[offset+8 : int(end)]
		switch string(body[offset : offset+4]) {
		case "fmt ":
			if len(chunk) < 16 {
				return 0, errors.New("WAV 编码信息不完整")
			}
			format := binary.LittleEndian.Uint16(chunk[:2])
			channels := uint32(binary.LittleEndian.Uint16(chunk[2:4]))
			samples := binary.LittleEndian.Uint32(chunk[4:8])
			bits := uint32(binary.LittleEndian.Uint16(chunk[14:16]))
			if format != 1 && format != 3 || channels < 1 || channels > 8 || samples < 8000 || samples > 192000 || bits != 8 && bits != 16 && bits != 24 && bits != 32 {
				return 0, errors.New("WAV 编码不受支持")
			}
			alignment = channels * (bits / 8)
			rate = samples * alignment
			if binary.LittleEndian.Uint32(chunk[8:12]) != rate || uint32(binary.LittleEndian.Uint16(chunk[12:14])) != alignment {
				return 0, errors.New("WAV 采样大小不一致")
			}
		case "data":
			dataBytes += size
		}
		offset = int(end + (size % 2))
	}
	if rate == 0 || dataBytes == 0 || alignment == 0 || dataBytes%uint64(alignment) != 0 {
		return 0, errors.New("WAV 音轨不完整")
	}
	duration := float64(dataBytes) / float64(rate)
	if duration > 3600 {
		return 0, errors.New("WAV 超过导出时长上限")
	}
	return duration, nil
}
