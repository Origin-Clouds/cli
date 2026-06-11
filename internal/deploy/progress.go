package deploy

import (
	"fmt"
	"time"

	"github.com/briandowns/spinner"
)

type Progress struct {
	s *spinner.Spinner
}

func NewProgress() *Progress {
	return &Progress{}
}

func (p *Progress) StartStage(msg string) {
	p.stop()
	s := spinner.New(spinner.CharSets[14], 100*time.Millisecond)
	s.Prefix = msg + " "
	s.Start()
	p.s = s
}

func (p *Progress) UpdateMessage(msg string) {
	if p.s != nil {
		p.s.Suffix = " " + msg
	}
}

func (p *Progress) CompleteStage(msg string) {
	if p.s != nil {
		p.s.FinalMSG = fmt.Sprintf("✔ %s\n", msg)
		p.stop()
	}
	p.s = nil
}

func (p *Progress) FailStage(msg string) {
	if p.s != nil {
		p.s.FinalMSG = fmt.Sprintf("✗ %s\n", msg)
		p.stop()
	}
	p.s = nil
}

func (p *Progress) Stop() {
	p.stop()
	p.s = nil
}

func (p *Progress) stop() {
	if p.s != nil {
		p.s.Stop()
	}
}
