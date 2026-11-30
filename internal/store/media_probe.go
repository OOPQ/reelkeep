package store

import "time"

type MediaProbe struct {
	UID           string  `json:"uid"`
	Token         string  `json:"token"`
	Container     string  `json:"container"`
	VideoCodec    string  `json:"videoCodec"`
	Width         int     `json:"width"`
	Height        int     `json:"height"`
	FPS           float64 `json:"fps"`
	Bitrate       int64   `json:"bitrate"`
	AudioCodec    string  `json:"audioCodec"`
	AudioChannels int     `json:"audioChannels"`
	AudioBitrate  int64   `json:"audioBitrate"`
	Duration      float64 `json:"duration"`
	FileSize      int64   `json:"fileSize"`
	ProbedAt      string  `json:"probedAt"`
}

func (s *Store) SaveMediaProbe(p MediaProbe) error {
	if p.ProbedAt == "" {
		p.ProbedAt = time.Now().Format("2006-01-02 15:04:05")
	}
	_, err := s.db.Exec(`INSERT INTO media_probe
		(uid, token, container, video_codec, width, height, fps, bitrate,
		 audio_codec, audio_channels, audio_bitrate, duration, file_size, probed_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(uid) DO UPDATE SET token=excluded.token, container=excluded.container,
		  video_codec=excluded.video_codec, width=excluded.width, height=excluded.height,
		  fps=excluded.fps, bitrate=excluded.bitrate, audio_codec=excluded.audio_codec,
		  audio_channels=excluded.audio_channels, audio_bitrate=excluded.audio_bitrate,
		  duration=excluded.duration, file_size=excluded.file_size, probed_at=excluded.probed_at`,
		p.UID, p.Token, p.Container, p.VideoCodec, p.Width, p.Height, p.FPS, p.Bitrate,
		p.AudioCodec, p.AudioChannels, p.AudioBitrate, p.Duration, p.FileSize, p.ProbedAt)
	return err
}

func (s *Store) MediaProbe(uid string) (MediaProbe, bool, error) {
	var p MediaProbe
	err := s.db.QueryRow(`SELECT COALESCE(uid,''), COALESCE(token,''), COALESCE(container,''),
		COALESCE(video_codec,''), COALESCE(width,0), COALESCE(height,0), COALESCE(fps,0),
		COALESCE(bitrate,0), COALESCE(audio_codec,''), COALESCE(audio_channels,0),
		COALESCE(audio_bitrate,0), COALESCE(duration,0), COALESCE(file_size,0),
		COALESCE(probed_at,'') FROM media_probe WHERE uid=?`, uid).Scan(
		&p.UID, &p.Token, &p.Container, &p.VideoCodec, &p.Width, &p.Height, &p.FPS,
		&p.Bitrate, &p.AudioCodec, &p.AudioChannels, &p.AudioBitrate, &p.Duration,
		&p.FileSize, &p.ProbedAt)
	if err != nil {
		return p, false, nil
	}
	return p, true, nil
}
