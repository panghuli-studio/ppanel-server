package schema

import (
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/golang-migrate/migrate/v4"
	"github.com/perfect-panel/backend/pkg/orm"
	"gorm.io/gorm"

	"github.com/golang-migrate/migrate/v4/source/iofs"
)

func TestEmbeddedUpstreamMigrationsHaveUniqueVersions(t *testing.T) {
	for _, dialect := range []string{"mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			source, err := iofs.New(sqlFiles, "database/"+dialect)
			if err != nil {
				t.Fatal(err)
			}
			if err := source.Close(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestForkAndUpstreamMigrationTracks(t *testing.T) {
	for _, driver := range []struct{ name, driver, env string }{
		{"mysql", orm.DriverMySQL, "PPANEL_TEST_MYSQL_DSN"},
		{"mariadb", orm.DriverMySQL, "PPANEL_LTS_TEST_MARIADB_DSN"},
		{"postgres", orm.DriverPostgres, "PPANEL_TEST_POSTGRES_DSN"},
	} {
		for _, state := range []string{"fresh", "fork-3024", "fork-past-3024", "upstream-3024"} {
			t.Run(driver.name+"/"+state, func(t *testing.T) {
				checkMigrationTrackUpgrade(t, driver.driver, driver.env, state)
			})
		}
	}
}

func checkMigrationTrackUpgrade(t *testing.T, driver, env, state string) {
	t.Helper()
	shared := os.Getenv(env)
	if shared == "" {
		t.Skipf("set %s to run", env)
	}
	dsn := scratchDatabase(t, driver, shared)
	db := connectForTest(t, driver, dsn)
	prepareMigrationTrackState(t, driver, dsn, state, db)
	if err := Up(driver, dsn); err != nil && !errors.Is(err, NoChange) {
		t.Fatal(err)
	}
	for _, column := range []struct{ table, name string }{{"order", "payment_session"}, {"servers", "target_version"}, {"servers", "listener_revision"}} {
		if !db.Migrator().HasColumn(column.table, column.name) {
			t.Fatalf("missing %s.%s after %s", column.table, column.name, state)
		}
	}
	assertMigrationTrackVersions(t, driver, db)
	if err := Up(driver, dsn); !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("second Up = %v, want no change", err)
	}
}

func prepareMigrationTrackState(t *testing.T, driver, dsn, state string, db *gorm.DB) {
	t.Helper()
	if state == "fresh" {
		return
	}
	client, err := Migrate(driver, dsn)
	if err != nil {
		t.Fatal(err)
	}
	if state == "upstream-3024" {
		err = client.Migrate(3024)
	} else {
		err = client.Migrate(3023)
		if err == nil {
			err = db.Exec("ALTER TABLE servers ADD COLUMN target_version varchar(64) NOT NULL DEFAULT ''").Error
		}
		if err == nil {
			err = client.Force(3024)
		}
		if err == nil && state == "fork-past-3024" {
			err = client.Up()
		}
	}
	sourceErr, dbErr := client.Close()
	if err := errors.Join(err, sourceErr, dbErr); err != nil {
		t.Fatal(err)
	}
}

func assertMigrationTrackVersions(t *testing.T, driver string, db *gorm.DB) {
	t.Helper()
	source, err := iofs.New(sqlFiles, "database/"+driver)
	if err != nil {
		t.Fatal(err)
	}
	wantVersion, err := source.First()
	if err == nil {
		for {
			next, nextErr := source.Next(wantVersion)
			if os.IsNotExist(nextErr) {
				break
			}
			if nextErr != nil {
				t.Fatal(nextErr)
			}
			wantVersion = next
		}
	}
	if closeErr := source.Close(); err != nil || closeErr != nil {
		t.Fatal(errors.Join(err, closeErr))
	}
	for _, track := range []struct {
		table string
		want  uint
	}{{"schema_migrations", wantVersion}, {"schema_migrations_fork", 1}} {
		var version uint
		if err := db.Raw(fmt.Sprintf("SELECT version FROM %s", track.table)).Scan(&version).Error; err != nil {
			t.Fatal(err)
		}
		if version != track.want {
			t.Fatalf("%s version = %d, want %d", track.table, version, track.want)
		}
	}
}

type fakePaymentRepair struct {
	present  bool
	probeErr error
	applied  int
}

func (f *fakePaymentRepair) HasPaymentSession() (bool, error) { return f.present, f.probeErr }
func (f *fakePaymentRepair) ApplyPaymentSession() error       { f.applied++; return nil }

func TestLegacyForkPaymentSessionRepair(t *testing.T) {
	for _, tc := range []struct {
		name    string
		version *fakeVersion
		present bool
		want    int
	}{
		{"fork at collision", &fakeVersion{version: 3024}, false, 1},
		{"fork past collision", &fakeVersion{version: 3026}, false, 1},
		{"upstream migration applied", &fakeVersion{version: 3026}, true, 0},
		{"older database", &fakeVersion{version: 3023}, false, 0},
		{"dirty database", &fakeVersion{version: 3024, dirty: true}, false, 0},
		{"fresh database", &fakeVersion{err: migrate.ErrNilVersion}, false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repair := &fakePaymentRepair{present: tc.present}
			if err := repairLegacyForkPaymentSession(tc.version, repair); err != nil {
				t.Fatal(err)
			}
			if repair.applied != tc.want {
				t.Fatalf("applied %d times, want %d", repair.applied, tc.want)
			}
		})
	}
	repair := &fakePaymentRepair{probeErr: errors.New("probe failed")}
	if err := repairLegacyForkPaymentSession(&fakeVersion{version: 3024}, repair); err == nil || repair.applied != 0 {
		t.Fatal("failed probe must stop migration")
	}
}
