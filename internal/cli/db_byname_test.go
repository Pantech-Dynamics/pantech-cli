package cli

import (
	"strings"
	"testing"
)

func TestDBGetMySQLByNameShowsTheFallbackAndSendsTheName(t *testing.T) {
	body := func(engine string, fallback string) string {
		return `{"id":"db_1","name":"app","engine":"` + engine + `","version":"8.4","port":3306,"fallback_port":` + fallback + `,
			"hostname":"db-1.af-abj-1.db.example.test","admin_username":"dbadmin","zone_id":"af-abj-1",
			"desired_state":"running","observed_state":"running","access_rules":[]}`
	}
	cases := []struct {
		name, engine, fallback string
		want, not              []string
	}{
		{"mysql by name", "mysql", "3310",
			[]string{"db-1.af-abj-1.db.example.test:3306", "port 3310 for clients that cannot send the host name",
				"mysql -h db-1.af-abj-1.db.example.test -P 3306 -u dbadmin -p --ssl-mode=REQUIRED --tls-sni-servername=db-1.af-abj-1.db.example.test"}, nil},
		{"mysql reached privately", "mysql", "null",
			[]string{"mysql -h db-1.af-abj-1.db.example.test -P 3306 -u dbadmin -p --ssl-mode=REQUIRED"},
			[]string{"tls-sni-servername", "cannot send the host name"}},
		{"mariadb by name", "mariadb", "3311",
			[]string{"port 3311 for clients", "mariadb -h db-1.af-abj-1.db.example.test -P 3306 -u dbadmin -p --ssl"},
			[]string{"tls-sni-servername"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f, srv := newFakeAPI(t)
			f.on("GET /databases/db_1", 200, body(c.engine, c.fallback))
			r := run(t, srv, "", "db", "get", "db_1")
			if r.err != nil {
				t.Fatal(r.err)
			}
			got := r.stdout + r.stderr
			for _, w := range c.want {
				if !strings.Contains(got, w) {
					t.Fatalf("output lacks %q:\n%s", w, got)
				}
			}
			for _, w := range c.not {
				if strings.Contains(got, w) {
					t.Fatalf("output has %q:\n%s", w, got)
				}
			}
		})
	}
}
