@{
    # Single source of truth for pinned toolchain versions and downloads.
    #
    # Integrity is verified one of two ways, never skipped:
    #   Sha256           - a literal pinned checksum (offline-verifiable).
    #   Sha256Url + Match - the vendor's official checksum file is fetched over
    #                       the same TLS; the line whose filename matches Match
    #                       supplies the expected hash. This mirrors the proven
    #                       node bootstrap in scripts/setup.ps1 and avoids
    #                       hand-copied hashes drifting from the pinned file.
    #
    # Every Url and Sha256Url must be https (CI enforces this), and every
    # downloadable entry must carry exactly one of Sha256 or Sha256Url.

    Node = @{
        Version   = 'v24.16.0'
        Url       = 'https://nodejs.org/dist/v24.16.0/node-v24.16.0-win-x64.zip'
        Sha256Url = 'https://nodejs.org/dist/v24.16.0/SHASUMS256.txt'
        Match     = 'node-v24.16.0-win-x64.zip'
        DirName   = 'node-v24.16.0-win-x64'
        ProbePath = 'node.exe'
    }

    Go = @{
        # go.work, every go.mod and CI name the same version, and
        # test-installer.ps1 holds them together. The checksum is the one
        # https://go.dev/dl/ lists for this file; go.dev answers <url>.sha256
        # with a web page, so it cannot be fetched beside the download.
        Version   = 'go1.26.12'
        Url       = 'https://go.dev/dl/go1.26.12.windows-amd64.zip'
        Sha256    = '9c7ccefaccc9865cc5493fb02f6eddc053d45acbc6e86f30ab6c400613d7fcf4'
        DirName   = 'go1.26.12'
        ProbePath = 'bin\go.exe'
    }

    Wails = @{
        # Installed via `go install` (module@version), not a downloaded archive,
        # so it is pinned by module version rather than a file checksum.
        Version = 'v2.12.0'
        Module  = 'github.com/wailsapp/wails/v2/cmd/wails@v2.12.0'
    }

    Jdk = @{
        # Eclipse Temurin 17 (LTS) portable zip for the Android build only.
        Version   = '17.0.12+7'
        Url       = 'https://github.com/adoptium/temurin17-binaries/releases/download/jdk-17.0.12%2B7/OpenJDK17U-jdk_x64_windows_hotspot_17.0.12_7.zip'
        # Adoptium publishes a sibling .sha256.txt: "<hash>  <filename>".
        Sha256Url = 'https://github.com/adoptium/temurin17-binaries/releases/download/jdk-17.0.12%2B7/OpenJDK17U-jdk_x64_windows_hotspot_17.0.12_7.zip.sha256.txt'
        Match     = 'OpenJDK17U-jdk_x64_windows_hotspot_17.0.12_7.zip'
        DirName   = 'jdk-17.0.12+7'
        ProbePath = 'bin\java.exe'
    }

    AndroidCmdlineTools = @{
        # Android SDK command-line tools; sdkmanager fetches the rest. The
        # checksum is published beside the download on developer.android.com.
        # License acceptance remains an explicit build-android.ps1 decision.
        Version   = '15859902'
        Url       = 'https://dl.google.com/android/repository/commandlinetools-win-15859902_latest.zip'
        Sha256    = '90ae805d20434428bffcb699c290860f19bb5f66a67e6b330067e3de801fb04a'
        DirName   = 'android-cmdline-tools'
        ProbePath = 'bin\sdkmanager.bat'
    }

    # System-only dependencies: detected or instructed, never downloaded blind.
    Git = @{
        MinVersion = '2.40'
        Note       = 'You already have git (you cloned this repo). The installer only checks the version.'
    }

    WebView2 = @{
        Note = 'Evergreen WebView2 Runtime ships with Windows 11. If absent, install.ps1 offers per-user winget installation and otherwise fails with the official manual-install URL.'
    }
}
