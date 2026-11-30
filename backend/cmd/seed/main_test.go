package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"traceline/internal/auth"
)

func TestResolveDemoPassword(t *testing.T) {
	t.Run("defaults to strong demo password when unset", func(t *testing.T) {
		t.Setenv(seedPasswordEnvVar, "")
		pw, err := resolveDemoPassword()
		require.NoError(t, err)
		assert.Equal(t, defaultDemoPassword, pw)
		assert.NoError(t, auth.ValidatePasswordStrength(pw))
	})

	t.Run("accepts valid custom SEED_DEMO_PASSWORD", func(t *testing.T) {
		t.Setenv(seedPasswordEnvVar, "CustomStrong!99")
		pw, err := resolveDemoPassword()
		require.NoError(t, err)
		assert.Equal(t, "CustomStrong!99", pw)
	})

	t.Run("rejects weak SEED_DEMO_PASSWORD", func(t *testing.T) {
		t.Setenv(seedPasswordEnvVar, "weak")
		_, err := resolveDemoPassword()
		require.Error(t, err)
		assert.Contains(t, err.Error(), seedPasswordEnvVar)
	})
}

func TestBuildSeedPlan_InvariantsAndDeterminism(t *testing.T) {
	fixedNow := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	plan1 := buildSeedPlan(fixedNow)
	plan2 := buildSeedPlan(fixedNow.Add(48 * time.Hour))

	// 3 users: owner, member, viewer
	require.Len(t, plan1.Users, 3)
	assert.Equal(t, []string{"owner", "member", "viewer"}, []string{
		plan1.Users[0].Role,
		plan1.Users[1].Role,
		plan1.Users[2].Role,
	})
	assert.Equal(t, []string{"owner@traceline.dev", "member@traceline.dev", "viewer@traceline.dev"}, []string{
		plan1.Users[0].Email,
		plan1.Users[1].Email,
		plan1.Users[2].Email,
	})

	// 1 workspace: Acme Corp (acme) owned by owner@traceline.dev
	assert.Equal(t, "Acme Corp", plan1.Workspace.Name)
	assert.Equal(t, "acme", plan1.Workspace.Slug)
	assert.Equal(t, "owner@traceline.dev", plan1.Workspace.OwnerEmail)

	// 2 projects: ENG & WEB
	require.Len(t, plan1.Projects, 2)
	assert.Equal(t, "ENG", plan1.Projects[0].Key)
	assert.Equal(t, "WEB", plan1.Projects[1].Key)

	// 4 columns per project with expected categories and WIP limit 3 on In Progress
	require.Len(t, plan1.Columns, 8)
	for _, p := range plan1.Projects {
		var projCols []seedColumn
		for _, c := range plan1.Columns {
			if c.ProjectKey == p.Key {
				projCols = append(projCols, c)
			}
		}
		require.Len(t, projCols, 4)
		assert.Equal(t, "Backlog", projCols[0].Name)
		assert.Equal(t, "backlog", projCols[0].Category)
		assert.Equal(t, "Todo", projCols[1].Name)
		assert.Equal(t, "unstarted", projCols[1].Category)
		assert.Equal(t, "In Progress", projCols[2].Name)
		assert.Equal(t, "started", projCols[2].Category)
		assert.Equal(t, 3, projCols[2].WipLimit)
		assert.Equal(t, "Done", projCols[3].Name)
		assert.Equal(t, "completed", projCols[3].Category)
	}

	// Cycles: 1 completed + 1 active per project
	require.Len(t, plan1.Cycles, 4)
	for _, p := range plan1.Projects {
		completedCount := 0
		activeCount := 0
		for _, cyc := range plan1.Cycles {
			if cyc.ProjectKey != p.Key {
				continue
			}
			assert.False(t, cyc.EndDate.Before(cyc.StartDate))
			switch cyc.Status {
			case "completed":
				completedCount++
				assert.True(t, cyc.EndDate.Before(fixedNow))
			case "active":
				activeCount++
				assert.True(t, !cyc.StartDate.After(fixedNow) && !cyc.EndDate.Before(fixedNow))
			default:
				t.Fatalf("unexpected cycle status: %s", cyc.Status)
			}
		}
		assert.Equal(t, 1, completedCount, "project %s completed cycle count", p.Key)
		assert.Equal(t, 1, activeCount, "project %s active cycle count", p.Key)
	}

	// Labels: bug, feature, infra, ux, security
	require.Len(t, plan1.Labels, 5)
	labelNames := make([]string, 0, len(plan1.Labels))
	for _, l := range plan1.Labels {
		labelNames = append(labelNames, l.Name)
		assert.Regexp(t, `^#[0-9A-Fa-f]{6}$`, l.ColorHex)
	}
	assert.Equal(t, []string{"bug", "feature", "infra", "ux", "security"}, labelNames)

	// Issues: 19 total (15 ENG + 4 WEB), 3 in ENG In Progress (at wip_limit = 3), 8 in ENG Backlog (for 6-per-column pagination), fractional positions 1000, 2000, ...
	assert.Len(t, plan1.Issues, 19)

	engInProgress := 0
	engBacklog := 0
	maxNumByProj := map[string]int{}
	colPositions := map[string][]float64{}
	for _, iss := range plan1.Issues {
		if iss.ProjectKey == "ENG" && iss.ColumnName == "In Progress" {
			engInProgress++
		}
		if iss.ProjectKey == "ENG" && iss.ColumnName == "Backlog" {
			engBacklog++
		}
		if iss.Number > maxNumByProj[iss.ProjectKey] {
			maxNumByProj[iss.ProjectKey] = iss.Number
		}
		key := iss.ProjectKey + ":" + iss.ColumnName
		colPositions[key] = append(colPositions[key], iss.Position)
	}
	assert.Equal(t, 3, engInProgress, "ENG In Progress should have 3 issues (at wip_limit=3)")
	assert.Equal(t, 8, engBacklog, "ENG Backlog should have 8 issues (for 6-per-column pagination)")
	assert.Equal(t, 15, maxNumByProj["ENG"])
	assert.Equal(t, 4, maxNumByProj["WEB"])

	for key, positions := range colPositions {
		for idx, pos := range positions {
			assert.Equal(t, float64((idx+1)*1000), pos, "fractional position mismatch in %s", key)
		}
	}

	// Deterministic IDs: valid UUIDs, unique across entities, stable across timestamps
	seenIDs := make(map[string]struct{})
	checkID := func(id string) {
		_, err := uuid.Parse(id)
		require.NoError(t, err, "invalid uuid: %s", id)
		_, dup := seenIDs[id]
		assert.False(t, dup, "duplicate deterministic id: %s", id)
		seenIDs[id] = struct{}{}
	}
	for _, u := range plan1.Users {
		checkID(u.ID)
	}
	checkID(plan1.Workspace.ID)
	for _, p := range plan1.Projects {
		checkID(p.ID)
	}
	for _, c := range plan1.Columns {
		checkID(c.ID)
	}
	for _, cyc := range plan1.Cycles {
		checkID(cyc.ID)
	}
	for _, l := range plan1.Labels {
		checkID(l.ID)
	}
	for _, iss := range plan1.Issues {
		checkID(iss.ID)
	}
	for _, cmt := range plan1.Comments {
		checkID(cmt.ID)
	}
	for _, act := range plan1.Activities {
		checkID(act.ID)
		assert.NotEmpty(t, act.EntityType)
		assert.NotEmpty(t, act.ActionType)
		assert.NotNil(t, act.Metadata)
	}

	assert.Equal(t, plan1.Users[0].ID, plan2.Users[0].ID)
	assert.Equal(t, plan1.Workspace.ID, plan2.Workspace.ID)
	assert.Equal(t, plan1.Issues[0].ID, plan2.Issues[0].ID)
	assert.Equal(t, plan1.Comments[0].ID, plan2.Comments[0].ID)
	assert.Equal(t, plan1.Activities[0].ID, plan2.Activities[0].ID)
}

type mockRow struct {
	val string
	err error
}

func (r mockRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	if len(dest) > 0 {
		if ptr, ok := dest[0].(*string); ok {
			*ptr = r.val
		}
	}
	return nil
}

type recordedExec struct {
	sql  string
	args []any
}

type mockSeedTx struct {
	execs          []recordedExec
	cyclesExists   bool
	insertedCycles map[string]string
}

func (m *mockSeedTx) Exec(_ context.Context, sql string, arguments ...any) (pgconn.CommandTag, error) {
	m.execs = append(m.execs, recordedExec{sql: sql, args: arguments})
	if strings.Contains(sql, "INSERT INTO cycles") && len(arguments) >= 7 {
		if m.insertedCycles == nil {
			m.insertedCycles = make(map[string]string)
		}
		id, _ := arguments[0].(string)
		projID, _ := arguments[2].(string)
		name, _ := arguments[3].(string)
		status, _ := arguments[6].(string)
		if status == "active" {
			m.insertedCycles[projID+":active"] = id
		} else {
			m.insertedCycles[projID+":"+name] = id
		}
	}
	return pgconn.CommandTag{}, nil
}

func (m *mockSeedTx) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	if strings.Contains(sql, "FROM cycles") && !m.cyclesExists {
		if len(args) >= 3 {
			projID, _ := args[1].(string)
			third, _ := args[2].(string)
			key := projID + ":" + third
			if strings.Contains(sql, "status = 'active'") {
				key = projID + ":active"
			}
			if id, ok := m.insertedCycles[key]; ok {
				return mockRow{val: id}
			}
		} else if len(args) == 2 && strings.Contains(sql, "status = 'active'") {
			projID, _ := args[1].(string)
			if id, ok := m.insertedCycles[projID+":active"]; ok {
				return mockRow{val: id}
			}
		}
		return mockRow{err: pgx.ErrNoRows}
	}
	return mockRow{val: uuid.NewString()}
}

func TestApplySeedPlan_SQLIdempotencyStructure(t *testing.T) {
	plan := buildSeedPlan(time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC))

	t.Run("fresh run uses ON CONFLICT DO NOTHING and syncs issue_seq", func(t *testing.T) {
		tx := &mockSeedTx{}
		err := applySeedPlan(context.Background(), tx, plan, "$argon2id$hash")
		require.NoError(t, err)

		var issueSeqUpdates int
		var cycleInserts int
		var commentInserts int
		var activityInserts int
		for _, ex := range tx.execs {
			upper := strings.ToUpper(ex.sql)
			if strings.Contains(upper, "INSERT INTO") {
				assert.Contains(t, upper, "ON CONFLICT", "all inserts must be idempotent: %s", ex.sql)
			}
			if strings.Contains(upper, "UPDATE PROJECTS") && strings.Contains(upper, "ISSUE_SEQ") {
				issueSeqUpdates++
			}
			if strings.Contains(upper, "INSERT INTO CYCLES") {
				cycleInserts++
			}
			if strings.Contains(upper, "INSERT INTO COMMENTS") {
				commentInserts++
			}
			if strings.Contains(upper, "INSERT INTO ACTIVITY_LOGS") {
				activityInserts++
			}
		}

		assert.Equal(t, len(plan.Projects), issueSeqUpdates)
		assert.Equal(t, len(plan.Cycles), cycleInserts)
		assert.Equal(t, len(plan.Comments), commentInserts)
		assert.Equal(t, len(plan.Activities), activityInserts)
	})

	t.Run("re-run skips inserting duplicate cycles when active/completed cycles already exist", func(t *testing.T) {
		tx := &mockSeedTx{cyclesExists: true}
		err := applySeedPlan(context.Background(), tx, plan, "$argon2id$hash")
		require.NoError(t, err)

		for _, ex := range tx.execs {
			assert.NotContains(t, strings.ToUpper(ex.sql), "INSERT INTO CYCLES")
		}
	})
}
