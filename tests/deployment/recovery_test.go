//go:build e2e

package deployment

import (
	"github.com/cornfeedhobo/searcharr/internal/store"
	"github.com/cornfeedhobo/searcharr/tests/fakearr"
	"github.com/cornfeedhobo/searcharr/tests/internal/fixture"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const progressSQL = `insert into search_history(instance_id,instance_name,skill,status) values(1,'mock','search_missing','pending');
insert into search_history_items(run_id,title,item_type,command_id,command_status) values(1,'movie','movie',984,'submitted');
insert into searched_items(instance_id,cache_key,title,item_type,history_item_id) values(1,'movie:1','movie','movie',1);`
const recordSQL = `select count(*) from instances i join searched_items p on i.id=p.instance_id join search_history_items h on p.history_item_id=h.id where h.command_id=984 and i.name='mock' and (select count(*) from pg_locks where locktype='advisory' and granted)=1`

func seed(t *testing.T, base string) {
	jar, _ := cookiejar.New(nil)
	client := http.Client{Jar: jar, Timeout: 10 * time.Second}
	r, e := client.Post(base+"/login", "application/x-www-form-urlencoded", strings.NewReader("username=admin&password=synthetic-login"))
	if e != nil {
		t.Fatal(e)
	}
	r.Body.Close()
	r, e = client.Post(base+"/api/instances", "application/json", strings.NewReader(`{"name":"mock","url":"http://127.0.0.1:1","type":"radarr","api_key":"synthetic-marker","enabled":false}`))
	if e != nil {
		t.Fatal(e)
	}
	r.Body.Close()
	if r.StatusCode != 201 {
		t.Fatal(r.Status)
	}
}
func TestClusterRecovery(t *testing.T) {
	ref := fixture.Image(t)
	fixture.Cluster(t, ref)
	k := func(a ...string) string { return fixture.Run(t, "kubectl", a...) }
	helm := func(a ...string) string { return fixture.Run(t, "helm", a...) }
	sql := func(s string) string {
		return k("exec", "db", "--", "psql", "-v", "ON_ERROR_STOP=1", "-U", "postgres", "-d", "searcharr_test", "-Atc", s)
	}
	label := "app.kubernetes.io/name=searcharr"
	pod := func(field string) string {
		if field == "probe" {
			return k("exec", "deploy/searcharr", "--", "/searcharr", "--healthcheck")
		}
		if field == "endpoints" {
			return k("get", "endpoints", "searcharr", "-o", "jsonpath={.subsets[*].addresses[*].ip}")
		}
		p := map[string]string{"ready": "ready", "restarts": "restartCount"}[field]
		return k("get", "pods", "-l", label, "-o", "jsonpath={.items[0].status.containerStatuses[0]."+p+"}")
	}
	rollout := func() { k("rollout", "status", "deployment/searcharr", "--timeout=180s") }
	file := filepath.Join(t.TempDir(), "base.yaml")
	yaml := strings.ReplaceAll(k("kustomize", "deploy/kustomize"), "ghcr.io/cornfeedhobo/searcharr/docker:latest", ref)
	yaml = strings.ReplaceAll(yaml, "imagePullPolicy: Always", "imagePullPolicy: Never")
	if e := os.WriteFile(file, []byte(yaml+"\n"), 0600); e != nil {
		t.Fatal(e)
	}
	k("create", "secret", "generic", "searcharr", "--from-literal=AUTH_PASSWORD=synthetic")
	k("apply", "-f", file)
	fixture.Wait(t, time.Minute, func() bool {
		return strings.Contains(k("get", "pods", "-l", label, "-o", "jsonpath={.items[*].status.containerStatuses[*].state.waiting.reason}"), "CreateContainerConfigError")
	})
	k("delete", "secret", "searcharr")
	fixture.Secret(t, "default", "synthetic-stable")
	rollout()
	forward := exec.Command("kubectl", "port-forward", "svc/searcharr", "18000:8000")
	if e := forward.Start(); e != nil {
		t.Fatal(e)
	}
	defer func() {
		if forward.ProcessState == nil {
			forward.Process.Kill()
			forward.Wait()
		}
	}()
	fixture.Wait(t, 20*time.Second, func() bool { return status("http://127.0.0.1:18000") == 200 })
	seed(t, "http://127.0.0.1:18000")
	forward.Process.Kill()
	forward.Wait()
	sql(progressSQL)
	k("rollout", "restart", "deployment/searcharr")
	rollout()
	if sql(recordSQL) != "1" {
		t.Fatal("lost state")
	}
	checkAvailability(t, sql, pod)
	if sql(recordSQL) != "1" {
		t.Fatal("lost ownership")
	}
	k("delete", "-f", file)
	k("wait", "--for=delete", "pods", "-l", label, "--timeout=90s")
	k("get", "secret", "searcharr")
	fixture.Wait(t, time.Minute, func() bool { return sql("select count(*) from pg_locks where locktype='advisory'") == "0" })
	args := []string{"--set-string", "image.repository=" + strings.TrimSuffix(ref, ":local") + ",image.tag=local,image.pullPolicy=Never", "--wait", "--timeout", "3m"}
	helm(append([]string{"install", "searcharr", "deploy/helm"}, args...)...)
	helm(append([]string{"upgrade", "searcharr", "deploy/helm", "--set-string", "config.LOG_LEVEL=DEBUG"}, args...)...)
	if sql(recordSQL) != "1" {
		t.Fatal("chart upgrade lost state")
	}
	helm("uninstall", "searcharr", "--wait")
	k("get", "secret", "searcharr")
	if sql("select count(*) from searched_items") != "1" {
		t.Fatal("uninstall changed database")
	}
	// Each alias has its own database so the Services can both become ready.
	for i, name := range []string{"demo", "tools-demo-35d2bbdc"} {
		key := "db" + strings.ReplaceAll(name, "-", "")
		sql("create database " + key)
		k("create", "secret", "generic", key, "--from-literal=AUTH_PASSWORD=synthetic", "--from-literal=DATABASE_URL=postgres://postgres:synthetic@db/"+key+"?sslmode=disable")
		a := []string{"install", name, "deploy/helm", "--set", "existingSecret=" + key}
		svc := "searcharr-" + name
		if i == 0 {
			a = append(a, "--set", "nameOverride=searcharr-tools")
			svc = "custom-searcharr-tools-demo-35d2bbdc"
		}
		notes := helm(append(a, args...)...)
		contains(t, notes, svc+".default.svc:8000", "rollout status")
		if k("get", "svc", svc, "-o", `jsonpath={.spec.selector.app\.kubernetes\.io/instance}`) != name {
			t.Fatal("selector collision")
		}
	}
	k("create", "service", "clusterip", "searcharr-occupied", "--tcp=8000")
	if exec.Command("helm", "install", "occupied", filepath.Join(fixture.Root(), "deploy/helm")).Run() == nil {
		t.Fatal("adopted occupied resource")
	}
}

func TestRestore(t *testing.T) {
	id, url := fixture.Database(t)
	arr := fakearr.New(t, "Radarr")
	ctx := t.Context()
	db, err := store.Open(ctx, url, "original")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if other, e := store.Open(ctx, url, "original"); e == nil {
		other.Close()
		t.Fatal("competing owner")
	}
	key, e := db.Seal("synthetic-marker")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec(ctx, "insert into instances(name,type,url,api_key,enabled) values('mock','radarr',$1,$2,false)", arr.URL, key); e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec(ctx, progressSQL); e != nil {
		t.Fatal(e)
	}
	db.Close()
	fixture.Run(t, "docker", "exec", id, "pg_dump", "-U", "postgres", "-Fc", "-f", "/tmp/db.dump", "searcharr_test")
	fixture.Run(t, "docker", "exec", id, "createdb", "-U", "postgres", "restored_test")
	fixture.Run(t, "docker", "exec", id, "pg_restore", "-U", "postgres", "--exit-on-error", "-d", "restored_test", "/tmp/db.dump")
	restored := strings.Replace(url, "searcharr_test", "restored_test", 1)
	if bad, e := store.Open(ctx, restored, "wrong"); e == nil {
		bad.Close()
		t.Fatal("wrong key accepted")
	}
	d, e := store.Open(ctx, restored, "original")
	if e != nil {
		t.Fatal(e)
	}
	defer d.Close()
	if e = d.Recover(ctx); e != nil {
		t.Fatal(e)
	}
	var count int
	if e = d.QueryRow(ctx, recordSQL).Scan(&count); e != nil || count != 1 || len(arr.Requests("POST /command")) != 0 {
		t.Fatal("recovery lost a record or repeated work", e)
	}
}
