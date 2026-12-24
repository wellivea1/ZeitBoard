import org.jetbrains.kotlin.gradle.dsl.JvmTarget

plugins {
    alias(libs.plugins.android.application)
    alias(libs.plugins.kotlin.compose)
}

val releaseKeystore = providers.environmentVariable("ZEITBOARD_KEYSTORE").orNull
val releaseKeystorePassword = providers.environmentVariable("ZEITBOARD_KEYSTORE_PASS").orNull
val releaseKeyAlias = providers.environmentVariable("ZEITBOARD_KEY_ALIAS").orNull
val releaseKeyPassword = providers.environmentVariable("ZEITBOARD_KEY_PASS").orNull
val releaseSigningConfigured = listOf(releaseKeystore, releaseKeystorePassword, releaseKeyAlias, releaseKeyPassword)
    .all { !it.isNullOrBlank() }

// The one version number of everything ZeitBoard ships, kept in core/version. The code Android compares
// follows from it: 0.2.1 is 201.
val zeitboardVersion = Regex("const Number = \"(\\d+)\\.(\\d+)\\.(\\d+)\"")
    .find(providers.fileContents(rootProject.layout.projectDirectory.file("../../core/version/version.go")).asText.get())
    .let(::requireNotNull).destructured.toList().map(String::toInt)

android {
    namespace = "org.non24.planner"
    compileSdk {
        version = release(36) {
            minorApiLevel = 1
        }
    }

    signingConfigs {
        if (releaseSigningConfigured) {
            create("zeitboardRelease") {
                storeFile = file(requireNotNull(releaseKeystore))
                storePassword = requireNotNull(releaseKeystorePassword)
                keyAlias = requireNotNull(releaseKeyAlias)
                keyPassword = requireNotNull(releaseKeyPassword)
            }
        }
    }

    defaultConfig {
        applicationId = "org.non24.planner"
        minSdk = 26
        targetSdk = 36
        versionCode = zeitboardVersion.let { (major, minor, patch) -> major * 10_000 + minor * 100 + patch }
        versionName = zeitboardVersion.joinToString(".")

        testInstrumentationRunner = "androidx.test.runner.AndroidJUnitRunner"
    }

    buildTypes {
        release {
            signingConfig = signingConfigs.findByName("zeitboardRelease")
            isMinifyEnabled = false
            proguardFiles(
                getDefaultProguardFile("proguard-android-optimize.txt"),
                "proguard-rules.pro",
            )
        }
    }

    buildFeatures {
        compose = true
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    testOptions {
        unitTests.all {
            it.useJUnit()
        }
    }
}

kotlin {
    compilerOptions {
        jvmTarget = JvmTarget.JVM_17
    }
}

dependencies {
    implementation(libs.androidx.core.ktx)
    implementation(libs.androidx.activity.compose)
    implementation(libs.androidx.navigation.compose)
    implementation(libs.androidx.lifecycle.runtime.compose)
    implementation(libs.androidx.lifecycle.viewmodel.compose)
    implementation(libs.androidx.health.connect)
    implementation(libs.kotlinx.coroutines.android)
    implementation(libs.androidx.work.runtime)
    implementation(libs.kotlinx.serialization.json)
    // Scanning the QR Code on the computer, on the phone alone: neither of
    // these asks a Google service, or any other.
    implementation(libs.androidx.camera.camera2)
    implementation(libs.androidx.camera.lifecycle)
    implementation(libs.androidx.camera.compose)
    implementation(libs.zxing.core)

    implementation(platform(libs.androidx.compose.bom))
    implementation(libs.androidx.compose.ui)
    implementation(libs.androidx.compose.ui.tooling.preview)
    implementation(libs.androidx.compose.material3)
    debugImplementation(libs.androidx.compose.ui.tooling)

    testImplementation(libs.junit)
    testImplementation(libs.kotlinx.coroutines.test)

    androidTestImplementation(libs.androidx.test.core.ktx)
    androidTestImplementation(libs.androidx.test.runner)
    androidTestImplementation(libs.androidx.test.ext.junit.ktx)
}
