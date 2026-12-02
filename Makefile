.PHONY: test build-frontend build-cli build-app sign-macos check-worker clean

SIGN_IDENTITY ?= Developer ID Application: xiangdong li (6NQM3XP5RF)

test:
	go test -v -race ./...

build-frontend:
	cd frontend && pnpm install && pnpm run build

build-cli:
	go build -o bin/panehop-agent ./cmd/panehop-agent
	go build -o bin/panehop-signal ./cmd/panehop-signal

build-app: build-frontend
	wails build

sign-macos:
	wails build -s -nosyncgomod
	codesign --force --deep --options runtime --timestamp \
		--entitlements build/darwin/entitlements.plist \
		--sign "$(SIGN_IDENTITY)" build/bin/PaneHop.app
	codesign --verify --deep --strict --verbose=2 build/bin/PaneHop.app
	rm -f build/bin/PaneHop-0.2.0-arm64.dmg
	hdiutil create -volname "PaneHop" -srcfolder build/bin/PaneHop.app -ov -format UDZO build/bin/PaneHop-0.2.0-arm64.dmg
	codesign --force --timestamp --sign "$(SIGN_IDENTITY)" build/bin/PaneHop-0.2.0-arm64.dmg

check-worker:
	cd signaling/cf-worker && pnpm install && pnpm run typecheck

clean:
	rm -rf bin build/bin frontend/dist
