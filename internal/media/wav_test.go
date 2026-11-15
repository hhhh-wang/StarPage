package media

import (
	"encoding/binary"
	"testing"
)

func TestWAVDurationRequiresCompletePCMFrames(t *testing.T) {
	body := make([]byte, 16044)
	copy(body[:4], "RIFF")
	binary.LittleEndian.PutUint32(body[4:8], 16036)
	copy(body[8:16], "WAVEfmt ")
	binary.LittleEndian.PutUint32(body[16:20], 16)
	binary.LittleEndian.PutUint16(body[20:22], 1)
	binary.LittleEndian.PutUint16(body[22:24], 1)
	binary.LittleEndian.PutUint32(body[24:28], 8000)
	binary.LittleEndian.PutUint32(body[28:32], 16000)
	binary.LittleEndian.PutUint16(body[32:34], 2)
	binary.LittleEndian.PutUint16(body[34:36], 16)
	copy(body[36:40], "data")
	binary.LittleEndian.PutUint32(body[40:44], 16000)
	if duration, err := WAVDuration(body); err != nil || duration != 1 {
		t.Fatal("没有读取真实 PCM 时长", duration, err)
	}
	for _, change := range []func([]byte){func(value []byte) { value[4] = 0 }, func(value []byte) { value[32] = 1 }, func(value []byte) { value[40] = 1 }} {
		invalid := append([]byte(nil), body...)
		change(invalid)
		if _, err := WAVDuration(invalid); err == nil {
			t.Fatal("损坏音频仍返回成功时长")
		}
	}
}
