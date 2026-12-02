# Continuous integration

Pull-request updates cancel obsolete validation runs. Runs on integration branches
and release operations finish normally. Existing test commands and required check
names are preserved. Public repository jobs use standard GitHub-hosted runners;
private jobs keep their organization runner configuration.

HTTP performance measurements run by manual dispatch. Build/vet/unit, race,
vulnerability, generated-code and migration checks remain on PRs.
