package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"time"
)

func tonePacket(index int) []byte {
	b := make([]byte, packetBytes)
	for j := 0; j < samples; j++ {
		x := 0.048 * 32768 * math.Sin(2*math.Pi*997*float64(index*samples+j)/rate)
		binary.LittleEndian.PutUint16(b[j*2:], uint16(int16(x)))
	}
	return b
}

func checkRoute(id string) (float64, error) {
	out, err := openSink(id)
	if err != nil {
		return 0, err
	}
	finish, err := startProbe(id)
	if err != nil {
		out.Close()
		return 0, err
	}
	player := newPlayout(100, 40, false)
	failed := make(chan error, 1)
	player.fail = func(err error) { failed <- err }
	go player.run(out)
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	for i := 0; i < 50; i++ {
		player.push(tonePacket(i))
		select {
		case err = <-failed:
			player.close()
			finish()
			return 0, err
		case <-tick.C:
		}
	}
	time.Sleep(100 * time.Millisecond)
	player.close()
	amplitude := finish()
	if amplitude < .002 {
		return amplitude, errors.New("未检测到回传信号，请确认声桥的麦克风权限和虚拟设备音量")
	}
	if amplitude > .4 {
		return amplitude, fmt.Errorf("电平过高，请降低虚拟设备增益后重试")
	}
	return amplitude, nil
}
