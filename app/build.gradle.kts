plugins {
    id("com.android.application")
}

android {
    namespace = "app.mhyai"
    compileSdk = 34

    defaultConfig {
        applicationId = "app.mhyai"
        minSdk = 26
        targetSdk = 34
        versionCode = (System.getenv("GITHUB_RUN_NUMBER") ?: "1").toInt() + 1
        versionName = "1.0." + (System.getenv("GITHUB_RUN_NUMBER") ?: "0")
    }

    // Repo ini publik, jadi kunci tanda tangan rilis tidak pernah disimpan di sini.
    // APK rilis dibangun tanpa tanda tangan lalu ditandatangani terpisah oleh pemiliknya.
    buildTypes {
        release {
            isMinifyEnabled = false
            ndk { abiFilters += listOf("arm64-v8a", "armeabi-v7a") }
        }
        debug {
            ndk { abiFilters += listOf("x86_64", "arm64-v8a") }
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    lint {
        checkReleaseBuilds = false
        abortOnError = false
    }
}

dependencies {
    // Mesin bot (Go) yang dibangun dengan gomobile
    implementation(files("libs/engine.aar"))
    // Hapus latar foto di perangkat
    implementation("com.google.android.gms:play-services-mlkit-subject-segmentation:16.0.0-beta1")
    implementation("com.google.android.gms:play-services-base:18.5.0")
    // Menjalankan model suara tiruan di HP
    implementation("com.microsoft.onnxruntime:onnxruntime-android:1.22.0")
}
