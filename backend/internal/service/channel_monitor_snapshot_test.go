package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type monitorSnapshotRepo struct {
	ChannelMonitorRepository
	loads int
	fail  bool
}

func (r *monitorSnapshotRepo) ListEnabled(context.Context) ([]*ChannelMonitor, error) {
	return []*ChannelMonitor{{ID: 1, IntervalSeconds: 60, JitterSeconds: 5, PrimaryModel: "flash", ExtraModels: []string{"pro", "new"}}}, nil
}

func (r *monitorSnapshotRepo) ListLatestForMonitorIDs(context.Context, []int64) (map[int64][]*ChannelMonitorLatest, error) {
	r.loads++
	if r.fail {
		return nil, errors.New("unavailable")
	}
	return map[int64][]*ChannelMonitorLatest{1: {
		{Model: "flash", Status: MonitorStatusOperational, CheckedAt: time.Unix(1000, 0)},
		{Model: "pro", Status: MonitorStatusError, CheckedAt: time.Unix(995, 0)},
	}}, nil
}

func (*monitorSnapshotRepo) ComputeAvailabilityForMonitors(context.Context, []int64, int) (map[int64][]*ChannelMonitorAvailability, error) {
	return nil, nil
}
func (*monitorSnapshotRepo) ListRecentHistoryForMonitors(context.Context, []int64, map[int64]string, int) (map[int64][]*ChannelMonitorHistoryEntry, error) {
	return nil, nil
}

func TestChannelMonitorSnapshotPerModel(t *testing.T) {
	repo := &monitorSnapshotRepo{}
	svc := NewChannelMonitorService(repo, nil)
	views, err := svc.ListUserView(context.Background())
	require.NoError(t, err)
	require.Len(t, views, 1)
	require.Equal(t, 1, repo.loads)
	v := views[0]
	require.Equal(t, int64(1000), v.PrimaryCheckedAt.Unix())
	require.Equal(t, MonitorStatusError, v.ExtraModels[0].Status)
	require.Equal(t, int64(995), v.ExtraModels[0].CheckedAt.Unix())
	require.Nil(t, v.ExtraModels[1].CheckedAt)
	require.Equal(t, 130+int((monitorRequestTimeout+monitorPingTimeout+monitorRunOneBuffer).Seconds()), v.ValidForSeconds)
	repo.fail = true
	_, err = svc.ListUserView(context.Background())
	require.Error(t, err)
}
