.PHONY: dev build test admin admin-build android android-release deploy rollback

dev:            ## Run all backend services locally
	./scripts/dev.sh

build:          ## Build service binaries into backend/bin
	cd backend && for s in gateway auth billing generation analytics; do go build -o bin/$$s ./services/$$s/cmd; done

test:
	cd backend && go vet ./... && go test ./...

admin:          ## Admin panel dev server on :5173
	cd admin-web && npm install && npm run dev

admin-build:
	cd admin-web && npm install && npm run build

android:        ## Debug APK into apk/
	cd android && ./gradlew assembleDebug && cp app/build/outputs/apk/debug/app-debug.apk ../apk/Napev-debug.apk

android-release: ## Signed release APK and AAB for RuStore into apk/
	cd android && ./gradlew assembleRelease bundleRelease && \
	cp app/build/outputs/apk/release/app-release.apk ../apk/Napev-1.0.0-release.apk && \
	cp app/build/outputs/bundle/release/app-release.aab ../apk/Napev-1.0.0-release.aab

deploy:         ## Build a release and ship it to the server
	./deploy/deploy.sh

rollback:       ## Switch the server back to the previous release
	./deploy/deploy.sh rollback
