import org.gradle.api.artifacts.component.ModuleComponentIdentifier
import org.gradle.api.artifacts.result.ResolvedComponentResult
import org.gradle.api.artifacts.result.ResolvedDependencyResult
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

/**
 * Puts the licences of everything that others made and the app holds into one text, licences.txt, which Settings
 * shows. A library nobody has looked at yet stops the build.
 */
abstract class GatherLicences : DefaultTask() {
    /** What is inside, as "group:name:version". */
    @get:Input
    abstract val libraries: ListProperty<String>

    @get:InputFile
    @get:PathSensitive(PathSensitivity.NONE)
    abstract val own: RegularFileProperty

    @get:InputDirectory
    @get:PathSensitive(PathSensitivity.RELATIVE)
    abstract val texts: DirectoryProperty

    @get:OutputDirectory
    abstract val assets: DirectoryProperty

    /** A licence, whose text is in a file, and what it covers: one work with a name of its own, or libraries. */
    private data class Terms(val name: String, val work: String?, val file: String, val covers: Regex)

    @TaskAction
    fun gather() {
        val google = "(auto\\.value|code\\.findbugs|dagger|errorprone|guava|j2objc|zxing)"
        val terms = listOf(
            Terms("Apache License 2.0", null, "Apache-2.0.txt", Regex("(androidx\\.|org\\.jetbrains|org\\.jspecify:|jakarta\\.inject:|javax\\.inject:|com\\.google\\.$google:).*")),
            Terms("BSD", "libyuv", "BSD-LibYuv.txt", Regex("androidx\\.camera:camera-core:.*")),
            Terms("BSD", "Protocol Buffers", "BSD-ProtocolBuffers.txt", Regex("androidx\\.health\\.connect:connect-client-external-protobuf:.*")),
            Terms("MIT", "Checker Framework", "MIT-CheckerFramework.txt", Regex("org\\.checkerframework:checker-qual:.*")),
        )
        libraries.get().firstOrNull { library -> terms.none { it.covers.matches(library) } }?.let {
            throw GradleException("Nobody has looked at the licence of $it yet. Read it, add its text to licences/ and name it in GatherLicences.")
        }
        val parts = mutableListOf(Triple("MIT", "ZeitBoard", own.get().asFile.readText()))
        for ((name, file) in listOf("Newsreader" to "OFL-Newsreader.txt", "Public Sans" to "OFL-PublicSans.txt")) {
            parts += Triple("SIL Open Font License", name, texts.file(file).get().asFile.readText())
        }
        for (term in terms) {
            val works = libraries.get().filter { term.covers.matches(it) }.sorted().joinToString { it.substringBeforeLast(':') + " " + it.substringAfterLast(':') }
            if (works.isNotEmpty()) parts += Triple(term.name, term.work ?: works, texts.file(term.file).get().asFile.readText())
        }
        val between = "\n" + "=".repeat(78) + "\n"
        assets.file("licences.txt").get().asFile.writeText(
            parts.joinToString(between) { (name, works, text) -> "$name\n$works\n\n${text.replace("\r\n", "\n").trim('\n', '\u000c')}\n" },
        )
    }
}

androidComponents.onVariants { variant ->
    val inside = variant.runtimeConfiguration.incoming.resolutionResult.rootComponent.map { root ->
        val seen = sortedSetOf<String>()
        fun look(component: ResolvedComponentResult) {
            for (dependency in component.dependencies.filterIsInstance<ResolvedDependencyResult>()) {
                val id = dependency.selected.id as? ModuleComponentIdentifier ?: continue
                if (seen.add("${id.group}:${id.module}:${id.version}")) look(dependency.selected)
            }
        }
        look(root)
        seen.toList()
    }
    val gather = tasks.register<GatherLicences>("gather${variant.name.replaceFirstChar(Char::uppercase)}Licences") {
        libraries = inside
        own = rootProject.layout.projectDirectory.file("../../LICENSE")
        texts = layout.projectDirectory.dir("licences")
    }
    variant.sources.assets?.addGeneratedSourceDirectory(gather, GatherLicences::assets)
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
