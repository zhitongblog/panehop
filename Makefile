.PHONY: test build-frontend build-cli build-app sign-macos notarize-macos check-worker clean

SIGN_IDENTITY ?= Developer ID Application: xiangdong li (6NQM3XP5RF)
NOTARY_PROFILE ?= panehop-notary
VERSION ?= 0.5.0
DMG_PATH := build/bin/PaneHop-$(VERSION)-arm64.dmg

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
	rm -rf build/dmg-stage "$(DMG_PATH)"
	mkdir -p build/dmg-stage
	ditto build/bin/PaneHop.app build/dmg-stage/PaneHop.app
	ln -s /Applications build/dmg-stage/Applications
	hdiutil create -volname "PaneHop" -srcfolder build/dmg-stage -ov -format UDZO "$(DMG_PATH)"
	rm -rf build/dmg-stage
	codesign --force --timestamp --sign "$(SIGN_IDENTITY)" "$(DMG_PATH)"

notarize-macos: sign-macos
	xcrun notarytool submit "$(DMG_PATH)" --keychain-profile "$(NOTARY_PROFILE)" --wait
	xcrun stapler staple "$(DMG_PATH)"
	xcrun stapler validate "$(DMG_PATH)"
	spctl -a -t open --context context:primary-signature -v "$(DMG_PATH)"

check-worker:
	cd signaling/cf-worker && pnpm install && pnpm run typecheck

clean:
	rm -rf bin build/bin frontend/dist
