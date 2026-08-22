package store_test

import (
	"testing"
	"time"

	"github.com/lacsar712/relayctl/internal/model"
	"github.com/lacsar712/relayctl/internal/store"
)

func TestSnapshotClone(t *testing.T) {
	st := store.NewSetpointStore("sub-1")
	st.ReplaceAll(map[model.BayID]model.BayCurrent{
		"a": {BayID: "a", MeanM: 1, SensorN: 1},
	}, model.PlantModeStandby)
	s := st.Snapshot(time.Now())
	s.Bays["a"] = model.BayCurrent{MeanM: 99}
	s2 := st.Snapshot(time.Now())
	if s2.Bays["a"].MeanM != 1 {
		t.Fatal("snapshot alias leaked")
	}
}
