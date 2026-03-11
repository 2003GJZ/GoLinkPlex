package transport

import "time"

type SlidingWindowConfig struct {
	MinSize     uint32
	MaxSize     uint32
	InitialSize uint32
	MTUBytes    uint32
}

type SlidingWindow struct {
	cfg         SlidingWindowConfig
	size        uint32
	minRTT      time.Duration
	smoothedRTT time.Duration
}

func NewSlidingWindow(cfg SlidingWindowConfig) *SlidingWindow {
	if cfg.MinSize == 0 {
		cfg.MinSize = 1
	}
	if cfg.MaxSize == 0 || cfg.MaxSize < cfg.MinSize {
		cfg.MaxSize = cfg.MinSize
	}
	if cfg.InitialSize < cfg.MinSize {
		cfg.InitialSize = cfg.MinSize
	}
	if cfg.InitialSize > cfg.MaxSize {
		cfg.InitialSize = cfg.MaxSize
	}
	if cfg.MTUBytes == 0 {
		cfg.MTUBytes = 1200
	}

	return &SlidingWindow{
		cfg:  cfg,
		size: cfg.InitialSize,
	}
}

func (w *SlidingWindow) Size() uint32 {
	return w.size
}

func (w *SlidingWindow) SmoothedRTT() time.Duration {
	return w.smoothedRTT
}

func (w *SlidingWindow) UpdateRTT(sample time.Duration, bandwidthBytesPerSec int64) uint32 {
	if sample <= 0 {
		return w.size
	}

	if w.smoothedRTT == 0 {
		w.smoothedRTT = sample
		w.minRTT = sample
	} else {
		const alpha = 0.125
		w.smoothedRTT = time.Duration((1-alpha)*float64(w.smoothedRTT) + alpha*float64(sample))
		if sample < w.minRTT {
			w.minRTT = sample
		}
	}

	target := w.size
	if bandwidthBytesPerSec > 0 {
		target = w.targetWindowSize(bandwidthBytesPerSec)
	}

	if w.minRTT > 0 && sample > w.minRTT*3/2 {
		target = maxUint32(w.cfg.MinSize, target*3/4)
	}

	w.size = easeToward(w.size, clampUint32(target, w.cfg.MinSize, w.cfg.MaxSize))
	return w.size
}

func (w *SlidingWindow) targetWindowSize(bandwidthBytesPerSec int64) uint32 {
	if bandwidthBytesPerSec <= 0 {
		return w.size
	}
	rtt := w.smoothedRTT
	if rtt <= 0 {
		rtt = 50 * time.Millisecond
	}

	bdpBytes := float64(bandwidthBytesPerSec) * rtt.Seconds()
	packets := uint32(bdpBytes / float64(w.cfg.MTUBytes))
	if bdpBytes-float64(packets)*float64(w.cfg.MTUBytes) > 0 {
		packets++
	}
	if packets == 0 {
		packets = 1
	}
	return clampUint32(packets, w.cfg.MinSize, w.cfg.MaxSize)
}

func easeToward(current, target uint32) uint32 {
	if current == target {
		return current
	}
	if target > current {
		step := (target - current) / 2
		if step == 0 {
			step = 1
		}
		return current + step
	}

	step := (current - target) / 2
	if step == 0 {
		step = 1
	}
	return current - step
}

func clampUint32(v, minV, maxV uint32) uint32 {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}

func maxUint32(a, b uint32) uint32 {
	if a > b {
		return a
	}
	return b
}
