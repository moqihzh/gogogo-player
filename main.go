package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image/color"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/audio/mp3"
	"github.com/hajimehoshi/ebiten/v2/audio/wav"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

const (
	sampleRate = 48000
	screenW    = 960
	screenH    = 600
)

type playerUI struct {
	ctx      *audio.Context
	player   *audio.Player
	track    string
	duration time.Duration

	isPlaying bool
	volume    float64
	progress  float64

	visualizer []float64
	lastUpdate time.Time
	err        string
}

func newPlayerUI() *playerUI {
	ctx := audio.NewContext(sampleRate)
	ui := &playerUI{
		ctx:        ctx,
		volume:     0.8,
		visualizer: make([]float64, 48),
		lastUpdate: time.Now(),
	}

	fileArg := ""
	if len(os.Args) > 1 {
		fileArg = os.Args[1]
	}
	if err := ui.loadAudio(fileArg); err != nil {
		ui.err = err.Error()
	}
	return ui
}

func (p *playerUI) loadAudio(path string) error {
	if p.player != nil {
		_ = p.player.Close()
	}

	if path == "" {
		path = "__demo_synth__.wav"
		stream, dur, err := demoWavTone(196, 7*time.Second)
		if err != nil {
			return err
		}
		player, err := p.ctx.NewPlayer(stream)
		if err != nil {
			return err
		}
		p.player = player
		p.track = "Demo Tone (Drop file path in arg to load music)"
		p.duration = dur
		p.player.SetVolume(p.volume)
		return nil
	}

	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()

	ext := strings.ToLower(filepath.Ext(path))
	var (
		stream audio.ReadSeekCloser
		dur    time.Duration
	)

	switch ext {
	case ".mp3":
		decoded, err := mp3.DecodeWithSampleRate(sampleRate, f)
		if err != nil {
			return fmt.Errorf("decode mp3: %w", err)
		}
		stream = decoded
		dur = decoded.Length()
	case ".wav":
		decoded, err := wav.DecodeWithSampleRate(sampleRate, f)
		if err != nil {
			return fmt.Errorf("decode wav: %w", err)
		}
		stream = decoded
		dur = decoded.Length()
	default:
		return fmt.Errorf("unsupported file: %s (supports .mp3/.wav)", ext)
	}

	player, err := p.ctx.NewPlayer(stream)
	if err != nil {
		return err
	}
	p.player = player
	p.track = filepath.Base(path)
	p.duration = dur
	p.player.SetVolume(p.volume)
	return nil
}

func demoWavTone(freq float64, duration time.Duration) (audio.ReadSeekCloser, time.Duration, error) {
	samples := int(float64(sampleRate) * duration.Seconds())
	buf := new(bytes.Buffer)

	dataSize := samples * 2 * 2
	riffSize := 36 + dataSize

	write := func(v any) error {
		return binary.Write(buf, binary.LittleEndian, v)
	}

	buf.WriteString("RIFF")
	if err := write(uint32(riffSize)); err != nil {
		return nil, 0, err
	}
	buf.WriteString("WAVEfmt ")
	if err := write(uint32(16)); err != nil {
		return nil, 0, err
	}
	if err := write(uint16(1)); err != nil {
		return nil, 0, err
	}
	if err := write(uint16(2)); err != nil {
		return nil, 0, err
	}
	if err := write(uint32(sampleRate)); err != nil {
		return nil, 0, err
	}
	if err := write(uint32(sampleRate * 2 * 2)); err != nil {
		return nil, 0, err
	}
	if err := write(uint16(4)); err != nil {
		return nil, 0, err
	}
	if err := write(uint16(16)); err != nil {
		return nil, 0, err
	}
	buf.WriteString("data")
	if err := write(uint32(dataSize)); err != nil {
		return nil, 0, err
	}

	for i := 0; i < samples; i++ {
		t := float64(i) / sampleRate
		env := 0.6 * math.Exp(-t*0.08)
		v := int16(math.Sin(2*math.Pi*freq*t) * 25000 * env)
		if err := write(v); err != nil {
			return nil, 0, err
		}
		if err := write(v); err != nil {
			return nil, 0, err
		}
	}

	decoded, err := wav.DecodeWithSampleRate(sampleRate, bytes.NewReader(buf.Bytes()))
	if err != nil {
		return nil, 0, err
	}
	return decoded, decoded.Length(), nil
}

func (p *playerUI) Update() error {
	if p.player == nil {
		return nil
	}

	if inpututil.IsKeyJustPressed(ebiten.KeySpace) {
		if p.isPlaying {
			p.player.Pause()
			p.isPlaying = false
		} else {
			p.player.Play()
			p.isPlaying = true
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowUp) {
		p.volume = math.Min(1, p.volume+0.05)
		p.player.SetVolume(p.volume)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowDown) {
		p.volume = math.Max(0, p.volume-0.05)
		p.player.SetVolume(p.volume)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyR) {
		p.player.Rewind()
		if p.isPlaying {
			p.player.Play()
		}
	}

	now := time.Now()
	dt := now.Sub(p.lastUpdate).Seconds()
	p.lastUpdate = now
	pos := p.player.Current()

	if p.duration > 0 {
		p.progress = math.Min(1, float64(pos)/float64(p.duration))
	}

	for i := range p.visualizer {
		phase := float64(i)*0.27 + now.Sub(time.Unix(0, 0)).Seconds()*2.2
		target := 0.25 + 0.75*math.Abs(math.Sin(phase+float64(pos.Milliseconds())*0.002))
		if !p.isPlaying {
			target *= 0.25
		}
		p.visualizer[i] += (target - p.visualizer[i]) * math.Min(1, dt*8)
	}

	if p.progress >= 1 && p.duration > 0 {
		p.isPlaying = false
	}

	return nil
}

func (p *playerUI) Draw(screen *ebiten.Image) {
	screen.Fill(color.RGBA{R: 12, G: 14, B: 18, A: 255})

	panelX, panelY, panelW, panelH := float32(120), float32(90), float32(720), float32(420)
	vector.DrawFilledRect(screen, panelX, panelY, panelW, panelH, color.RGBA{R: 22, G: 25, B: 33, A: 245}, true)

	ebitenutil.DebugPrintAt(screen, "GOGOGO PLAYER", 150, 122)
	ebitenutil.DebugPrintAt(screen, p.track, 150, 154)

	if p.err != "" {
		ebitenutil.DebugPrintAt(screen, "ERROR: "+p.err, 150, 178)
	}

	barX, barY, barW, barH := float32(150), float32(485), float32(660), float32(10)
	vector.DrawFilledRect(screen, barX, barY, barW, barH, color.RGBA{R: 65, G: 70, B: 82, A: 255}, true)
	vector.DrawFilledRect(screen, barX, barY, barW*float32(p.progress), barH, color.RGBA{R: 86, G: 211, B: 163, A: 255}, true)

	startX := float32(155)
	for i, amp := range p.visualizer {
		h := float32(amp) * 180
		x := startX + float32(i)*13
		y := float32(410) - h
		vector.DrawFilledRect(screen, x, y, 9, h, color.RGBA{R: 116, G: 171, B: 255, A: 220}, true)
	}

	state := "Paused"
	if p.isPlaying {
		state = "Playing"
	}
	help := fmt.Sprintf("[%s] Space: Play/Pause  R: Restart  ↑/↓: Volume %.0f%%", state, p.volume*100)
	ebitenutil.DebugPrintAt(screen, help, 150, 525)
}

func (p *playerUI) Layout(_, _ int) (int, int) {
	return screenW, screenH
}

func main() {
	ebiten.SetWindowSize(screenW, screenH)
	ebiten.SetWindowTitle("GOGOGO Player · Go + GPU UI")
	if err := ebiten.RunGame(newPlayerUI()); err != nil {
		log.Fatal(err)
	}
}
