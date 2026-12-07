.PHONY: hooks

hooks:
	git config --local core.hooksPath .githooks
	chmod +x .githooks/*
	@echo "git hooks installed: .githooks"
