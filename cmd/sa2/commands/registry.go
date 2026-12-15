// Package commands assembles the command modules used by the executable and its process tests.
package commands

import (
	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/modules/auth"
	"github.com/victorx98/sa2-cli/internal/modules/classes"
	"github.com/victorx98/sa2-cli/internal/modules/commsessions"
	"github.com/victorx98/sa2-cli/internal/modules/contracts"
	"github.com/victorx98/sa2-cli/internal/modules/email"
	"github.com/victorx98/sa2-cli/internal/modules/files"
	"github.com/victorx98/sa2-cli/internal/modules/finance"
	"github.com/victorx98/sa2-cli/internal/modules/gap"
	"github.com/victorx98/sa2-cli/internal/modules/guides"
	"github.com/victorx98/sa2-cli/internal/modules/interviewknowledge"
	"github.com/victorx98/sa2-cli/internal/modules/mockinterviews"
	"github.com/victorx98/sa2-cli/internal/modules/placement"
	"github.com/victorx98/sa2-cli/internal/modules/recommletters"
	"github.com/victorx98/sa2-cli/internal/modules/reports"
	"github.com/victorx98/sa2-cli/internal/modules/resumes"
	"github.com/victorx98/sa2-cli/internal/modules/sessions"
	"github.com/victorx98/sa2-cli/internal/modules/settings"
	"github.com/victorx98/sa2-cli/internal/modules/studentfiles"
	"github.com/victorx98/sa2-cli/internal/modules/students"
	"github.com/victorx98/sa2-cli/internal/modules/talents"
	"github.com/victorx98/sa2-cli/internal/modules/writtentests"
)

func Registry() app.Registry {
	return app.NewRegistry(
		auth.Module,
		sessions.Module,
		commsessions.Module,
		classes.Module,
		reports.Module,
		students.Module,
		talents.Module,
		mockinterviews.Module,
		files.Module,
		finance.Module,
		email.Module,
		settings.Module,
		contracts.Module,
		gap.Module,
		placement.Module,
		guides.Module,
		resumes.Module,
		recommletters.Module,
		studentfiles.Module,
		writtentests.Module,
		interviewknowledge.Module,
	)
}
