package repo

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/goccy/go-yaml"
)

// composeService is the part of a Compose service these tests read. Ports and the settings that are lists
// in the file are lists here; a service's build is a string or a map, so it stays any.
type composeService struct {
	Image       string            `yaml:"image"`
	Build       any               `yaml:"build"`
	Command     []string          `yaml:"command"`
	User        string            `yaml:"user"`
	ReadOnly    bool              `yaml:"read_only"`
	CapDrop     []string          `yaml:"cap_drop"`
	CapAdd      []string          `yaml:"cap_add"`
	Privileged  bool              `yaml:"privileged"`
	SecurityOpt []string          `yaml:"security_opt"`
	Tmpfs       []string          `yaml:"tmpfs"`
	Ports       []string          `yaml:"ports"`
	Environment map[string]string `yaml:"environment"`
	Secrets     []string          `yaml:"secrets"`
	DependsOn   map[string]struct {
		Condition string `yaml:"condition"`
	} `yaml:"depends_on"`
}

type composeFile struct {
	Name     string                    `yaml:"name"`
	Services map[string]composeService `yaml:"services"`
	Secrets  map[string]struct {
		File string `yaml:"file"`
	} `yaml:"secrets"`
}

func readCompose(t *testing.T) composeFile {
	t.Helper()
	var file composeFile
	if err := yaml.Unmarshal([]byte(readFile(t, repoRoot(t), "compose.yaml")), &file); err != nil {
		t.Fatalf("compose.yaml does not parse: %v", err)
	}
	for _, name := range []string{"db", "migrate", "platform"} {
		if _, found := file.Services[name]; !found {
			t.Fatalf("compose.yaml has no service %q", name)
		}
	}
	return file
}

// Whoever reaches the platform on one machine is whoever holds its console, so the port is published on the
// host's loopback and nowhere else, and the database and the migration publish nothing at all.
func TestComposePublishesThePlatformOnLoopbackAlone(t *testing.T) {
	file := readCompose(t)
	if got, want := file.Services["platform"].Ports, []string{"127.0.0.1:8080:8080"}; !slices.Equal(got, want) {
		t.Errorf("platform publishes %q, want %q", got, want)
	}
	for _, name := range []string{"db", "migrate"} {
		if ports := file.Services[name].Ports; len(ports) != 0 {
			t.Errorf("%s publishes %q, want no port", name, ports)
		}
	}
}

// dbTmpfs is what the database writes outside its volume: its socket and its temporary files.
var dbTmpfs = []string{"/tmp", "/run/postgresql"}

func TestComposeServicesRunReadOnlyAsNonrootWithNoCapabilities(t *testing.T) {
	file := readCompose(t)
	numeric := regexp.MustCompile(`^[1-9][0-9]*:[1-9][0-9]*$`)
	for name, service := range file.Services {
		if !numeric.MatchString(service.User) {
			t.Errorf("%s runs as %q, want a numeric non-root user:group", name, service.User)
		}
		if !service.ReadOnly {
			t.Errorf("%s has a writable root file system, want read_only: true", name)
		}
		if !slices.Equal(service.CapDrop, []string{"ALL"}) {
			t.Errorf("%s drops %q, want [ALL]", name, service.CapDrop)
		}
		if len(service.CapAdd) != 0 || service.Privileged {
			t.Errorf("%s adds capabilities %q (privileged %v), want none", name, service.CapAdd, service.Privileged)
		}
		if !slices.Contains(service.SecurityOpt, "no-new-privileges:true") {
			t.Errorf("%s has security_opt %q, want no-new-privileges:true", name, service.SecurityOpt)
		}
	}
	for _, name := range []string{"platform", "migrate"} {
		if got := file.Services[name].User; got != "65532:65532" {
			t.Errorf("%s runs as %q, want the image's own 65532:65532", name, got)
		}
		if tmpfs := file.Services[name].Tmpfs; len(tmpfs) != 0 {
			t.Errorf("%s has tmpfs %q, want none: the platform writes nowhere", name, tmpfs)
		}
	}
	if got := file.Services["db"].Tmpfs; !slices.Equal(got, dbTmpfs) {
		t.Errorf("db has tmpfs %q, want %q", got, dbTmpfs)
	}
}

// A password in an environment is readable by every process of the container and by whoever inspects it. A
// secret reaches a container as a file, and a setting says where, in a variable that ends in _FILE.
func TestComposeReadsEverySecretFromAFile(t *testing.T) {
	file := readCompose(t)
	secretWord := regexp.MustCompile(`(?i)PASSWORD|SECRET|TOKEN|KEY|PASSPHRASE`)
	urlPassword := regexp.MustCompile(`://[^/@\s]*:[^/@\s]+@`)
	for name, service := range file.Services {
		for variable, value := range service.Environment {
			if secretWord.MatchString(variable) && !strings.HasSuffix(variable, "_FILE") {
				t.Errorf("%s sets %s, which names a secret and does not end in _FILE", name, variable)
			}
			if strings.HasSuffix(variable, "_FILE") && !strings.HasPrefix(value, "/run/secrets/") {
				t.Errorf("%s sets %s to %q, want a file under /run/secrets/", name, variable, value)
			}
			if urlPassword.MatchString(value) {
				t.Errorf("%s sets %s to a URL that carries a password", name, variable)
			}
		}
		for _, secret := range service.Secrets {
			declared, found := file.Secrets[secret]
			if !found {
				t.Errorf("%s uses the secret %q, which compose.yaml does not declare", name, secret)
			}
			if !strings.HasPrefix(declared.File, "./compose/secrets/") {
				t.Errorf("secret %q is %q, want a file under ./compose/secrets/", secret, declared.File)
			}
		}
	}
	for secret, source := range file.Secrets {
		if source.File == "" {
			t.Errorf("secret %q is no file", secret)
		}
	}
}

var imageDigest = regexp.MustCompile(`^[^@\s]+@sha256:[0-9a-f]{64}$`)

// A tag moves: an image from elsewhere is named by the digest it was reviewed at, and the platform's own is
// built from this directory, never pulled.
func TestComposeImagesArePinnedByDigestOrBuiltHere(t *testing.T) {
	for name, service := range readCompose(t).Services {
		switch {
		case service.Build != nil:
			if build, isString := service.Build.(string); isString && build != "." {
				t.Errorf("%s builds %q, want the repository's own context, .", name, build)
			}
		case !imageDigest.MatchString(service.Image):
			t.Errorf("%s runs %q, want an image@sha256:<digest> or a build of this directory", name, service.Image)
		}
	}
}

// The project has a name of its own, so that `make compose-down` removes this project's containers and no
// other's, and the three services start in the order the platform needs: the database answers, the schema is
// migrated once, then the platform serves.
func TestComposeStartsTheDatabaseThenMigratesThenServes(t *testing.T) {
	file := readCompose(t)
	if file.Name != "quorum-platform" {
		t.Errorf("the project is named %q, want quorum-platform", file.Name)
	}
	if got, want := file.Services["migrate"].Command, []string{"migrate"}; !slices.Equal(got, want) {
		t.Errorf("migrate runs %q, want %q", got, want)
	}
	if got, want := file.Services["platform"].Command, []string{"serve"}; !slices.Equal(got, want) {
		t.Errorf("platform runs %q, want %q", got, want)
	}
	if got := file.Services["migrate"].DependsOn["db"].Condition; got != "service_healthy" {
		t.Errorf("migrate waits for db as %q, want service_healthy", got)
	}
	if got := file.Services["platform"].DependsOn["migrate"].Condition; got != "service_completed_successfully" {
		t.Errorf("platform waits for migrate as %q, want service_completed_successfully", got)
	}

	want := map[string]string{
		"QUORUM_PLATFORM_LISTEN":                      "0.0.0.0:8080",
		"QUORUM_PLATFORM_LOCAL_PUBLISHED_ON_LOOPBACK": "true",
		"QUORUM_PLATFORM_PUBLIC_URL":                  "http://localhost:8080",
		"QUORUM_PLATFORM_DATABASE_URL":                "postgres://quorum_platform_app@db:5432/quorum_platform",
		"QUORUM_PLATFORM_DATABASE_PASSWORD_FILE":      "/run/secrets/app_password",
		"PGSSLMODE":                                   "disable",
	}
	for variable, value := range want {
		if got := file.Services["platform"].Environment[variable]; got != value {
			t.Errorf("platform sets %s to %q, want %q", variable, got, value)
		}
	}
	// migrate reads the database's settings and nothing else (PF101): no listener, no public URL, no mode.
	wantMigrate := map[string]string{
		"QUORUM_PLATFORM_DATABASE_URL":           "postgres://quorum_platform@db:5432/quorum_platform",
		"QUORUM_PLATFORM_DATABASE_PASSWORD_FILE": "/run/secrets/owner_password",
		"PGSSLMODE":                              "disable",
	}
	if got := file.Services["migrate"].Environment; !mapsEqual(got, wantMigrate) {
		t.Errorf("migrate sets %v, want %v", got, wantMigrate)
	}
}

func mapsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for key, value := range a {
		if other, found := b[key]; !found || other != value {
			return false
		}
	}
	return true
}

// The passwords go in the build context the moment `build: .` sends the directory to the daemon, and from
// there into a layer of the image. Git never holds them either.
func TestComposeSecretsAreInNeitherGitNorTheBuildContext(t *testing.T) {
	root := repoRoot(t)
	for _, ignore := range []string{".gitignore", ".dockerignore"} {
		found := false
		for _, line := range strings.Split(readFile(t, root, ignore), "\n") {
			if strings.TrimSpace(line) == "compose/secrets/" {
				found = true
			}
		}
		if !found {
			t.Errorf("%s has no line compose/secrets/: the passwords would reach %s", ignore, map[string]string{
				".gitignore": "a commit", ".dockerignore": "the image's build context"}[ignore])
		}
	}
}

// secretFiles are the three passwords make-secrets.sh makes, named as compose.yaml declares them.
var secretFiles = []string{"superuser_password", "owner_password", "app_password"}

func runMakeSecrets(t *testing.T, dir string) string {
	t.Helper()
	script := filepath.Join(repoRoot(t), "compose", "make-secrets.sh")
	out, err := exec.Command("sh", script, dir).CombinedOutput()
	if err != nil {
		t.Fatalf("make-secrets.sh %s: %v\n%s", dir, err, out)
	}
	return string(out)
}

func TestComposeSecretsAreWrittenOwnerOnly(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "secrets")
	first := runMakeSecrets(t, dir)

	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o700 {
		t.Errorf("the directory has mode %o, want 700", info.Mode().Perm())
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != len(secretFiles) {
		t.Errorf("the directory holds %d entries, want the %d passwords alone", len(entries), len(secretFiles))
	}

	passwords := map[string]string{}
	seen := map[string]bool{}
	for _, name := range secretFiles {
		path := filepath.Join(dir, name)
		stat, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		// Readable, since a container's user is not the host's and a Compose secret is the host's file as
		// it is: the directory, which is the owner's alone, keeps everyone else out (PF116).
		if stat.Mode().Perm() != 0o644 {
			t.Errorf("%s has mode %o, want 644", name, stat.Mode().Perm())
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		passwords[name] = string(raw)
		if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(passwords[name]) {
			t.Errorf("%s is not 64 hexadecimal characters with no newline: a password must hold 32 bytes of the system's randomness in a form no connection string or shell trips on", name)
		}
		if seen[passwords[name]] {
			t.Errorf("%s repeats another password", name)
		}
		seen[passwords[name]] = true
		if strings.Contains(first, passwords[name]) {
			t.Errorf("the script's output holds %s's value", name)
		}
	}

	// A second run keeps what is there: a new password with the old volume is a database that
	// refuses the platform (PF18).
	if second := runMakeSecrets(t, dir); strings.Contains(second, passwords["owner_password"]) {
		t.Errorf("the second run's output holds a password")
	}
	for _, name := range secretFiles {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if string(raw) != passwords[name] {
			t.Errorf("a second run changed %s", name)
		}
	}

	// And one that is missing is made again, the others left as they are.
	if err := os.Remove(filepath.Join(dir, "app_password")); err != nil {
		t.Fatal(err)
	}
	runMakeSecrets(t, dir)
	if raw, err := os.ReadFile(filepath.Join(dir, "owner_password")); err != nil || string(raw) != passwords["owner_password"] {
		t.Errorf("making app_password again changed owner_password")
	}
	if stat, err := os.Stat(filepath.Join(dir, "app_password")); err != nil || stat.Mode().Perm() != 0o644 {
		t.Errorf("app_password was not made again with mode 644: %v", err)
	}
}

// A directory the script did not make safe is refused before anything is written, whatever access its group
// or others have, and its mode is left as it is: the readable files are only as private as their directory.
func TestComposeSecretsAreRefusedInADirectoryOthersCanReach(t *testing.T) {
	script := filepath.Join(repoRoot(t), "compose", "make-secrets.sh")
	for _, mode := range []os.FileMode{0o750, 0o705, 0o755, 0o770, 0o701} {
		dir := filepath.Join(t.TempDir(), "secrets")
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(dir, mode); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command("sh", script, dir).CombinedOutput()
		if err == nil {
			t.Errorf("a directory of mode %o was accepted", mode)
		}
		if !strings.Contains(string(out), "chmod 700 "+dir) {
			t.Errorf("mode %o: the refusal is %q, want it to name the fix, chmod 700 %s", mode, out, dir)
		}
		if entries, _ := os.ReadDir(dir); len(entries) != 0 {
			t.Errorf("mode %o: the script wrote %d entries in a directory it refused", mode, len(entries))
		}
		if info, _ := os.Stat(dir); info.Mode().Perm() != mode {
			t.Errorf("mode %o: the script changed the directory's mode to %o", mode, info.Mode().Perm())
		}
	}

	// One that is closed is used as it is, with its files made.
	dir := filepath.Join(t.TempDir(), "secrets")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	runMakeSecrets(t, dir)
	if entries, _ := os.ReadDir(dir); len(entries) != len(secretFiles) {
		t.Errorf("a closed directory holds %d entries, want %d", len(entries), len(secretFiles))
	}
}

// A link that fails is a race lost to another run only when a file is there after it: one that fails with no
// file there, here a dangling link that holds the name, is a password the script cannot write. It says which, ends
// non-zero and leaves no temporary file behind.
func TestComposeSecretsSayAPasswordTheyCannotWrite(t *testing.T) {
	script := filepath.Join(repoRoot(t), "compose", "make-secrets.sh")
	dir := filepath.Join(t.TempDir(), "secrets")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "app_password")
	if err := os.Symlink(filepath.Join(t.TempDir(), "gone"), target); err != nil {
		t.Fatal(err)
	}

	out, err := exec.Command("sh", script, dir).CombinedOutput()

	if err == nil {
		t.Errorf("the script exited 0 although %s was not written: %q", target, out)
	}
	if !strings.Contains(string(out), "make-secrets: could not write "+target) {
		t.Errorf("the script said %q, want a sentence that names %s", out, target)
	}
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") {
			t.Errorf("the script left its temporary file %s", entry.Name())
		}
	}
}

// A password the script keeps is used as it is, mode and all. One that others cannot read is one the containers,
// whose users are not yours, cannot read on Linux, while Docker Desktop reads it: so the script warns on standard
// error, with the file, its mode and the remedy, and goes on. It never prints a password.
func TestComposeSecretsWarnOfAKeptPasswordOthersCannotRead(t *testing.T) {
	script := filepath.Join(repoRoot(t), "compose", "make-secrets.sh")
	dir := filepath.Join(t.TempDir(), "secrets")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	kept := map[string]os.FileMode{"superuser_password": 0o600, "owner_password": 0o640}
	values := map[string]string{"superuser_password": strings.Repeat("a1", 32), "owner_password": strings.Repeat("b2", 32)}
	for name, mode := range kept {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(values[name]), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
	}

	// The first run makes app_password beside the two it keeps; the second keeps all three.
	for run := 1; run <= 2; run++ {
		var stdout, stderr strings.Builder
		cmd := exec.Command("sh", script, dir)
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		if err := cmd.Run(); err != nil {
			t.Fatalf("run %d: the script failed, want it to warn and go on: %v\n%s", run, err, stderr.String())
		}
		if stdout.Len() != 0 {
			t.Errorf("run %d: the script printed %q on standard output, want nothing", run, stdout.String())
		}
		for name, mode := range kept {
			path := filepath.Join(dir, name)
			if want := fmt.Sprintf("make-secrets: %s is kept, with mode %o", path, mode); !strings.Contains(stderr.String(), want) {
				t.Errorf("run %d: the script said %q, want %q", run, stderr.String(), want)
			}
			if want := "chmod 644 " + path; !strings.Contains(stderr.String(), want) {
				t.Errorf("run %d: the warning of %s does not name the remedy, %s", run, name, want)
			}
			stat, err := os.Stat(path)
			if raw, _ := os.ReadFile(path); err != nil || string(raw) != values[name] || stat.Mode().Perm() != mode {
				t.Errorf("run %d: the script changed %s, which it keeps as it is", run, name)
			}
		}
		if strings.Contains(stderr.String(), "app_password") {
			t.Errorf("run %d: the script warned of app_password, which others can read: %q", run, stderr.String())
		}
		raw, _ := os.ReadFile(filepath.Join(dir, "app_password"))
		for _, value := range append([]string{string(raw)}, values["superuser_password"], values["owner_password"]) {
			if value != "" && strings.Contains(stderr.String(), value) {
				t.Errorf("run %d: the script printed a password", run)
			}
		}
	}
	if stat, err := os.Stat(filepath.Join(dir, "app_password")); err != nil || stat.Mode().Perm() != 0o644 {
		t.Errorf("app_password was not made with mode 644 beside the two kept: %v", err)
	}
}

// The init script is what gives the platform the roles PF18 asks for: the image's superuser only creates
// roles and a database, the owner is no superuser and bypasses no policy, the database is UTF8 (the history's
// text digests rest on it), and no password is ever on a command line another process can read.
func TestComposeInitScriptMakesTheRolesAndAUTF8DatabaseWithoutAPasswordOnACommandLine(t *testing.T) {
	root := repoRoot(t)
	script := readFile(t, root, "compose/initdb/10-app-role.sh")
	lower := strings.ToLower(script)

	for _, want := range []string{
		"set -eu",
		"create role quorum_platform login nosuperuser nobypassrls createdb",
		"create role quorum_platform_app login nosuperuser nobypassrls nocreatedb",
		"create database quorum_platform owner quorum_platform",
		"encoding 'utf8'",
		"template template0",
		"on_error_stop=1",
	} {
		if !strings.Contains(lower, want) {
			t.Errorf("the init script has no %q", want)
		}
	}
	for _, secret := range []string{"owner_password", "app_password"} {
		if !strings.Contains(script, "/run/secrets/"+secret) {
			t.Errorf("the init script does not read /run/secrets/%s", secret)
		}
	}
	// Nothing that prints, traces or passes a password along a command line.
	for _, banned := range []string{"set -x", "set -o xtrace", "echo ", "printf ", "pgpassword", "-v owner_password", "-v app_password", "password="} {
		for number, line := range strings.Split(lower, "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "#") {
				continue
			}
			if strings.Contains(line, banned) {
				t.Errorf("the init script's line %d holds %q, which prints a password or puts it on a command line", number+1, banned)
			}
		}
	}
	for _, name := range []string{"initdb/10-app-role.sh", "make-secrets.sh"} {
		info, err := os.Stat(filepath.Join(root, "compose", filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		// The image sources a script that is not executable, in its own shell, where `set -eu` would end it.
		if info.Mode().Perm()&0o100 == 0 {
			t.Errorf("%s is not executable", name)
		}
	}

	file := readCompose(t)
	for _, secret := range []string{"owner_password", "app_password"} {
		if !slices.Contains(file.Services["db"].Secrets, secret) {
			t.Errorf("db does not receive the secret %s that its init script reads", secret)
		}
	}
	if got := file.Services["db"].Environment["POSTGRES_USER"]; got != "postgres" {
		t.Errorf("db's superuser is %q, want the image's postgres", got)
	}
	if got := file.Services["db"].Environment["POSTGRES_PASSWORD_FILE"]; got != "/run/secrets/superuser_password" {
		t.Errorf("db reads the superuser's password from %q, want /run/secrets/superuser_password", got)
	}
}

// scriptLines are the lines of a script that do something: the comments are what it says, not what it does.
func scriptLines(script string) []string {
	var lines []string
	for _, line := range strings.Split(script, "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" && !strings.HasPrefix(trimmed, "#") {
			lines = append(lines, line)
		}
	}
	return lines
}

// The Compose check is the one-machine path tried on a Linux runner, and that path ends with a person at a terminal: the
// runner is started at a pseudo-terminal with no CI in its environment (GitHub's runners set it, and the runner never waits
// for a person there), the code it shows is allowed with the local admin's session, and the check waits for its exit 0 and the
// run. The code reaches the platform in a body and is printed nowhere, and the target builds the runner first, since the job
// builds nothing else.
func TestComposeCheckSubmitsFromATerminalAsAPersonDoes(t *testing.T) {
	root := repoRoot(t)
	script := strings.Join(scriptLines(readFile(t, root, "ci/compose/check.sh")), "\n")
	for _, want := range []string{
		"bin/compose-check/quorum-runner submit --url \"$base\" --project \"$slug\" internal/ingest/testdata/results/minimal.json",
		// The code the person types is the user code, which the terminal shows; the device code is the terminal's secret, which the script never sees.
		"user_code=$(terminals_code)",
		// One pseudo-terminal for each syntax of `script`, BSD's and util-linux's, and a person's environment.
		"script -q /dev/null \"$@\"",
		"script -qefc",
		"env -u CI -u ACTIONS_ID_TOKEN_REQUEST_URL -u ACTIONS_ID_TOKEN_REQUEST_TOKEN -u GITHUB_STEP_SUMMARY",
		"</dev/null",
		// The code is allowed as the page allows it: in a body, with the session's cookie and the header every write asks for.
		"\"$base/v1/projects/$slug/device-sign-ins\"",
		"--data-binary @-",
		"-b \"$work/jar\"",
		"X-Quorum-Platform: 1",
		// The exit and the run are what it waits for.
		"wait \"$terminal_pid\"",
		"submitted run #1 of $slug",
		"\"provenance\":\"upload\"",
	} {
		if !strings.Contains(script, want) {
			t.Errorf("check.sh does not hold %q", want)
		}
	}
	for number, line := range strings.Split(script, "\n") {
		// The code is in a body and in no address, no argument and no output: it is never echoed, and a shown screen has it masked.
		if strings.Contains(line, "user_code") && (strings.Contains(line, "echo") || strings.Contains(line, ">&2") || strings.Contains(line, "?code=")) {
			t.Errorf("check.sh prints or addresses the code on its line %d: %s", number+1, line)
		}
		if strings.Contains(line, "set -x") || strings.Contains(line, "set -o xtrace") {
			t.Errorf("check.sh traces its commands on its line %d, which would print the code", number+1)
		}
	}
	if !strings.Contains(script, "XXXX-XXXX") {
		t.Error("check.sh prints what the terminal showed without masking its code")
	}

	make := readFile(t, root, "Makefile")
	_, target, found := strings.Cut(make, "\ncompose-check:")
	if !found {
		t.Fatal("the Makefile has no compose-check")
	}
	recipe, _, _ := strings.Cut(target, "\n\n")
	// A build of its own: e2e-web-parts, which `make check` runs beside it, writes $(BUILDDIR)/quorum-runner through `build`.
	build := "GOTOOLCHAIN=auto $(GOBUILD) -o $(BUILDDIR)/compose-check/quorum-runner ./cmd/quorum-runner"
	before, after, found := strings.Cut(recipe, "sh ci/compose/check.sh")
	if !found || !strings.Contains(before, build) || strings.Contains(after, build) {
		t.Errorf("compose-check must build its own quorum-runner (%s) before it runs check.sh:\n%s", build, recipe)
	}
}

// The docker of the test below. As docker does, it answers a Ctrl-C even where its caller ignores it, which no shell
// script can.
const dockerThatAnswersCtrlC = `#!/usr/bin/perl
exit 0 unless grep { $_ eq "down" } @ARGV;
$SIG{INT} = sub { exit 130 };
sub note { open my $calls, ">>", $ENV{CALLS} or die; print $calls "$_[0]\n"; close $calls }
note("removing");
sleep 1;
note("removed");
`

// An interrupted compose-check is told to stop more than once: by the terminal's Ctrl-C, then by `make check`, which
// stops what it started. Neither a later signal to the shell nor a Ctrl-C that reaches `docker compose down` may leave
// the stack half removed: the next run would fail on what is left of it.
func TestComposeCheckRemovesItsStackWhenToldToStopAgain(t *testing.T) {
	// make check runs these tests in a background job, which ignores SIGINT: see TestCheckStopsWhatItStartedWhenInterrupted.
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, syscall.SIGINT)
	t.Cleanup(func() { signal.Stop(interrupts) })

	dir := t.TempDir()
	calls, work, printed := filepath.Join(dir, "calls"), filepath.Join(dir, "work"), filepath.Join(dir, "printed")
	// Nothing answers curl, so the script waits for the platform until it is told to stop.
	for rel, content := range map[string]string{
		"ci/compose/check.sh":     readFile(t, repoRoot(t), "ci/compose/check.sh"),
		"compose/make-secrets.sh": "",
		"bin/curl":                "#!/bin/sh\nexit 1\n",
		"bin/docker":              dockerThatAnswersCtrlC,
		"bin/mktemp":              "#!/bin/sh\nmkdir \"$WORK\" && echo \"$WORK\"\n",
	} {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	out, err := os.Create(printed)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()

	cmd := exec.CommandContext(t.Context(), "sh", "ci/compose/check.sh")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "PATH="+filepath.Join(dir, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"), "CALLS="+calls, "WORK="+work)
	cmd.Stdout, cmd.Stderr = out, out
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) })
	waitFor := func(path, text string) {
		t.Helper()
		for deadline := time.Now().Add(time.Minute); ; time.Sleep(10 * time.Millisecond) {
			if data, err := os.ReadFile(path); err == nil && strings.Contains(string(data), text) {
				return
			}
			if time.Now().After(deadline) {
				said, _ := os.ReadFile(printed)
				t.Fatalf("%q never came:\n%s", text, said)
			}
		}
	}

	waitFor(printed, "waiting for the platform")
	if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	waitFor(calls, "removing")
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err == nil {
		t.Error("an interrupted compose-check passes")
	}

	if done := readFile(t, dir, "calls"); !strings.Contains(done, "removed") {
		t.Errorf("the stack's removal did not end: %q", done)
	}
	if _, err := os.Stat(work); !errors.Is(err, fs.ErrNotExist) {
		said, _ := os.ReadFile(printed)
		t.Errorf("the cleanup was cut short: its directory is still there (%v):\n%s", err, said)
	}
}
