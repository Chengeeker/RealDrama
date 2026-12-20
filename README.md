# RealDrama

RealDrama is a video player for Android phones and Android TV. Import a subscription to browse and search its catalog, then stream episodes or save them for offline viewing.

[Download the latest APK](https://github.com/Chengeeker/RealDrama/releases/latest) · [Subscription guide](https://github.com/Chengeeker/RealDrama-Subscription#usage)

**Requires Android 8.0 or later and a 64-bit ARM system (`arm64-v8a`).**

## Get started

RealDrama starts with an empty catalog. You can add and update sources without reinstalling the app.

1. Install the APK from **Assets** on the release page. In RealDrama, open **Settings → Source management → Subscriptions and updates**.
2. Copy the [catalog URL](https://raw.githubusercontent.com/Chengeeker/RealDrama-Subscription/main/subscription.json) into the subscription field. Load the list and import the sources you want.
3. Return to **Source management → Enable and maintain** and turn on those sources.

Only import subscriptions you trust. Their scripts run on your device. Available titles and playback options depend on each source.

## Features

- Save favorites, follow creators, and pick up where you left off.
- Switch episodes and adjust playback speed without leaving full screen.
- Download multiple episodes and merge them into a single video on your device.
- Back up favorites, watch history, and preferences to a local file or a WebDAV server.

## Source and build

RealDrama uses Jetpack Compose for the interface, Go for the subscription runtime, and libmpv for playback. For the source of a specific APK, open its [release](https://github.com/Chengeeker/RealDrama/releases) and select the matching tag.

<details>
<summary>Build instructions and dependency sources</summary>

Use Python 3 and the JDK, Go, Android SDK, NDK, and CMake versions specified in the [Android workflow](.github/workflows/build.yml) and [go.mod](native/go.mod) at the selected tag. Set `ANDROID_HOME` to your Android SDK directory. From the repository root, run the following commands to build an unsigned ARM64 APK.

```sh
(cd native && go mod download && go mod verify)
python3 tools/prepare_native.py
bash ./gradlew :app:assembleRelease
```

- Go verifies [module checksums](native/go.sum). The [native build script](tools/prepare_native.py) builds the Go bridge and verifies the libmpv archive.
- Playback uses [libmpv Android v1.1.7](https://github.com/media-kit/libmpv-android-video-build/tree/v1.1.7/buildscripts).
- Export uses FFmpegKit Min-GPL 2.2.2. See the [Android wrapper](https://repo.maven.apache.org/maven2/com/antonkarpenko/ffmpeg-kit-min-gpl/2.2.2/ffmpeg-kit-min-gpl-2.2.2-sources.jar), [native build scripts](https://github.com/sk3llo/ffmpeg-kit/tree/android-apple-8.1.2), [dependency revisions](https://github.com/sk3llo/ffmpeg-kit/blob/android-apple-8.1.2/scripts/source.sh), and [FFmpeg n8.1.2](https://github.com/arthenica/FFmpeg/tree/n8.1.2).
- See the [file-level notices](app/src/main/assets/app_info/go-fhttp.txt) for [fhttp v0.6.9](https://github.com/bogdanfinn/fhttp/tree/v0.6.9) and the [Apache 2.0 license](app/src/main/assets/openhongguo_LICENSE.txt) for the [guest playback adapter](https://github.com/Sxuan-Coder/openhongguo/tree/b6504425279a0a22714649d38e53825459f78063).

</details>

## License

RealDrama and its original framework code are licensed under [GPL-3.0-only](LICENSE). Copies previously obtained under MIT retain those terms. When distributing a binary, provide the complete Corresponding Source and build scripts for that version.

Third-party components, subscriptions, and media retain their own terms. See the [license scope](app/src/main/assets/app_info/scope.txt), [component notices](app/src/main/assets/app_info/notices.json), and [media library credits](app/src/main/assets/app_info/media-components.txt).
