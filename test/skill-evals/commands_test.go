package skillevals

import (
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/victorx98/sa2-cli/cmd/sa2/commands"
	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/skills"
)

// Parse representative tasks through the same registry used by the released CLI.
// Checking access here catches accidental sign-in requirements on offline commands.
func TestBusinessGuideCommands(t *testing.T) {
	const id = "11111111-1111-4111-8111-111111111111"
	cases := []struct {
		guide, args string
		access      app.Access
	}{
		{"sa2-shared", "whoami", app.CredentialStore},
		{"sa2-finance", "finance settlements withdraw-confirmation --month 2026-11 --settlement-id S --out withdraw.plan", app.Authenticated},
		{"sa2-finance", "finance settlements withdraw-confirmation --plan withdraw.plan --confirm", app.Authenticated},
		{"sa2-finance", "finance settlements batch-mark-paid --month 2026-11 --input batch.json --out batch.plan", app.Authenticated},
		{"sa2-appeals", "appeals approve --plan approve.plan --confirm", app.Authenticated},
		{"sa2-shared", "login --feishu", app.CredentialStore},
		{"sa2-shared", "login --feishu --open-browser", app.CredentialStore},
		{"sa2-shared", "login --email 243099926@qq.com", app.CredentialStore},
		{"sa2-shared", "login --email 243099926@qq.com --password-stdin", app.CredentialStore},
		{"sa2-shared", "logout", app.CredentialStore},
		{"sa2-shared", "schema sessions plan create", app.Local},
		{"sa2-email", "email inbox list --is-read false", app.Authenticated},
		{"sa2-email", "email reply --plan reply.plan --confirm", app.Authenticated},
		{"sa2-shared", "skills read sa2-sessions references/errors.md", app.Local},
		{"sa2-talent-pool", "talents list --keyword Example", app.Authenticated},
		{"sa2-mentor-management", "mentors leaderboard --months 3", app.Authenticated},
		{"sa2-student-records", "students mentors recommend --student-id " + id, app.Authenticated},
		{"sa2-student-records", "students table query", app.Authenticated},
		{"sa2-student-records", "students records application-records --student-id " + id + " --kind interviews --channel proxy", app.Authenticated},
		{"sa2-student-records", "students offers delete --student-id " + id + " --offer-id " + id + " --confirm", app.Authenticated},
		{"sa2-student-records", "students incentives revoke --student-id " + id + " --contract-id " + id + " --incentive-type start", app.Authenticated},
		{"sa2-student-records", "students feishu send-referral-digest --student-id " + id, app.Authenticated},
		{"sa2-student-records", "students ai-profile snapshots --student-id " + id + " --type monthly", app.Authenticated},
		{"sa2-student-records", "students records schema --operation basic-info", app.Local},
		{"sa2-sessions", "sessions plan cancel --id " + id + " --reason rescheduling --out preview.plan", app.Authenticated},
		{"sa2-sessions", "sessions operation --request-id " + id, app.Authenticated},
		{"sa2-classes", "classes students add --class-id " + id + " --student-id " + id + " --contract-id " + id, app.Authenticated},
		{"sa2-classes", "classes sessions wait --id " + id, app.Authenticated},
		{"sa2-classes", "classes sessions update --id " + id + " --duration 90 --out update.plan", app.Authenticated},
		{"sa2-classes", "classes sessions cancel --plan cancel.plan --confirm", app.Authenticated},
		{"sa2-comm-sessions", "comm-sessions update --id " + id + " --duration 30", app.Authenticated},
		{"sa2-monthly-reports", "reports monthly milestone schema", app.Local},
		{"sa2-monthly-reports", "reports monthly latest --student-id " + id + " --lookback 3", app.Authenticated},
		{"sa2-mock-interviews", "interviews op mock-cancel --id " + id + " --reason rescheduling", app.Authenticated},
		{"sa2-files", "files direct-upload --file resume.pdf --out preview.plan", app.Authenticated},
		{"sa2-settings", "reference companies list --search Example", app.Authenticated},
		{"sa2-placement", "jobs list --type referral --keyword analyst --student-id " + id, app.Authenticated},
		{"sa2-placement", "jobs expire --id " + id + " --type proxy", app.Authenticated},
		{"sa2-placement", "applications status --id " + id + " --student-id " + id + " --status interviewed --from-status submitted --confirm", app.Authenticated},
		{"sa2-placement", "applications schema", app.Local},
		{"sa2-placement", "interview-registrations list --status interview_scheduled --group-by proxyTeacher", app.Authenticated},
		{"sa2-placement", "interview-registrations round --student-id " + id + " --id " + id + " --round first_interview --status interviewed --out round.plan", app.Authenticated},
		{"sa2-placement", "interview-registrations remove --plan remove.plan --confirm", app.Authenticated},
		{"sa2-placement", "referrals precheck --student-ids " + id + " --job-ids " + id, app.Authenticated},
		{"sa2-placement", "bd jobs students --job-id " + id + " --only-unrecommended true", app.Authenticated},
		{"sa2-placement", "proxy applications delete --application-id " + id + " --confirm", app.Authenticated},
		{"sa2-placement", "proxy permissions reset-password --user-ids " + id + " --password-stdin", app.Authenticated},
		{"sa2-placement", "job-archive mark-saved --id " + id, app.Authenticated},
		{"sa2-placement", "bd schema --operation assign", app.Local},
		{"sa2-settings", "service-types list --all", app.Authenticated},
		{"sa2-contracts", "contracts schema", app.Local},
		{"sa2-contracts", "contracts get --student-id " + id + " --contract-id " + id, app.Authenticated},
		{"sa2-contracts", "entitlements set-total --confirm --plan entitlement.plan", app.Authenticated},
		{"sa2-contracts", "products sop-templates list", app.Authenticated},
		{"sa2-gap-analysis", "gap records list --student-id " + id, app.Authenticated},
		{"sa2-gap-analysis", "gap eval submit --record-id " + id + " --draft-version 0", app.Authenticated},
		{"sa2-gap-analysis", "gap templates generate start --all --idempotency-key gap-example", app.Authenticated},
		{"sa2-resumes", "resumes list --student-id " + id, app.Authenticated},
		{"sa2-resumes", "resumes set-final --student-id " + id + " --resume-id " + id + " --purposes mass --out final.plan", app.Authenticated},
		{"sa2-resumes", "resumes bill --plan bill.plan --confirm", app.Authenticated},
		{"sa2-recomm-letters", "recomm-letters list --student-id " + id, app.Authenticated},
		{"sa2-student-files", "student-files list --student-id " + id, app.Authenticated},
		{"sa2-student-files", "student-files delete --student-id " + id + " --file-id " + id + " --out delete.plan", app.Authenticated},
		{"sa2-recomm-letters", "recomm-letters bill --student-id " + id + " --letter-id " + id + " --contract-id " + id + " --mentor-id " + id + " --out bill.plan", app.Authenticated},
		{"sa2-written-tests", "written-tests search --keyword Goldman", app.Authenticated},
		{"sa2-written-tests", "written-tests contents --folder-id " + id, app.Authenticated},
		{"sa2-written-tests", "written-tests folders move --folder-id " + id + " --to-root", app.Authenticated},
		{"sa2-written-tests", "written-tests files delete --file-id " + id + " --confirm", app.Authenticated},
		{"sa2-interview-knowledge", "interview-knowledge questions --companies Google --question-types coding", app.Authenticated},
		{"sa2-interview-knowledge", "interview-knowledge prep-pack --application-id " + id + " --target-round first_interview", app.Authenticated},
		{"sa2-interview-knowledge", "interview-knowledge generate-prep-pack --application-id " + id, app.Authenticated},
		{"sa2-interview-knowledge", "interview-knowledge schema --operation export", app.Local},
	}
	registry := commands.Registry()
	covered := map[string]bool{}
	for _, tc := range cases {
		t.Run(tc.guide+"/"+tc.args, func(t *testing.T) {
			if _, err := fs.Stat(skills.Guides, tc.guide+"/SKILL.md"); err != nil {
				t.Fatal(err)
			}
			cmd, argv, ok := registry.Lookup(strings.Fields(tc.args))
			if !ok {
				t.Fatal("command missing")
			}
			invocation, err := cmd.Parse(argv)
			if err != nil || invocation.Run == nil || invocation.Access != tc.access {
				t.Fatalf("access=%v err=%v", invocation.Access, err)
			}
			covered[tc.guide] = true
		})
	}
	dirs, err := skills.BusinessDirectories(os.DirFS("../../skills"))
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range dirs {
		if !covered[dir] {
			t.Errorf("%s has no command scenario", dir)
		}
	}
}
