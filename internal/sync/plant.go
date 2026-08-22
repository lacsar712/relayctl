package sync

import "time"

type Plant struct {
	permissive bool
	checkedAt  time.Time
}

func NewPlant() *Plant { return &Plant{permissive: true} }

func (p *Plant) Check() bool {
	p.checkedAt = time.Now().UTC()
	return p.permissive
}

func (p *Plant) SetPermissive(v bool) { p.permissive = v }
