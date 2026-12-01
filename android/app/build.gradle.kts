import java.util.Properties

plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
    id("org.jetbrains.kotlin.plugin.compose")
    id("org.jetbrains.kotlin.plugin.serialization")
}

// Keys live in local.properties (not committed):
//   napev.apiBaseUrl=https://api.napev.ru
//   napev.vkClientId=...        napev.vkClientSecret=...
//   napev.yandexClientId=...
val local = Properties().apply {
    val file = rootProject.file("local.properties")
    if (file.exists()) file.inputStream().use { load(it) }
}
// Release signing (not committed): keystore.properties next to local.properties.
val signing = Properties().apply {
    val file = rootProject.file("keystore.properties")
    if (file.exists()) file.inputStream().use { load(it) }
}

fun prop(name: String, default: String = ""): String =
    local.getProperty(name) ?: System.getenv(name.replace('.', '_').uppercase()) ?: default

val vkClientId = prop("napev.vkClientId")
val yandexClientId = prop("napev.yandexClientId")

android {
    namespace = "ru.napev.app"
    compileSdk = 37

    defaultConfig {
        applicationId = "ru.napev.app"
        minSdk = 26
        targetSdk = 36
        versionCode = 3
        versionName = "1.1.1"

        val apiBaseUrl = prop("napev.apiBaseUrl", "http://10.0.2.2:8080").trimEnd('/')
        buildConfigField("String", "API_BASE_URL", "\"$apiBaseUrl\"")
        // Legal pages live on the same site as the API.
        buildConfigField("String", "TERMS_URL", "\"$apiBaseUrl/terms\"")
        buildConfigField("String", "PRIVACY_URL", "\"$apiBaseUrl/privacy\"")
        buildConfigField("String", "VK_CLIENT_ID", "\"$vkClientId\"")
        buildConfigField("String", "YANDEX_CLIENT_ID", "\"$yandexClientId\"")

        addManifestPlaceholders(
            mapOf(
                // VK ID SDK
                "VKIDClientID" to vkClientId.ifBlank { "0" },
                "VKIDClientSecret" to prop("napev.vkClientSecret", "none"),
                "VKIDRedirectHost" to "vk.ru",
                "VKIDRedirectScheme" to "vk${vkClientId.ifBlank { "0" }}",
                // Yandex LoginSDK
                "YANDEX_CLIENT_ID" to yandexClientId.ifBlank { "none" },
                "YANDEX_OAUTH_HOST" to "oauth.yandex.ru",
            ),
        )
    }

    signingConfigs {
        if (!signing.isEmpty) {
            create("release") {
                storeFile = rootProject.file(signing.getProperty("storeFile"))
                storePassword = signing.getProperty("storePassword")
                keyAlias = signing.getProperty("keyAlias")
                keyPassword = signing.getProperty("keyPassword")
            }
        }
    }

    buildTypes {
        debug {
            // The local backend on the emulator is plain HTTP.
            manifestPlaceholders["cleartext"] = "true"
        }
        release {
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
            signingConfig = signingConfigs.findByName("release")
            manifestPlaceholders["cleartext"] = "false"
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    buildFeatures {
        compose = true
        buildConfig = true
    }

    packaging {
        resources.excludes += "/META-INF/{AL2.0,LGPL2.1}"
    }
}

kotlin {
    compilerOptions {
        jvmTarget.set(org.jetbrains.kotlin.gradle.dsl.JvmTarget.JVM_17)
    }
}

dependencies {
    implementation(platform("androidx.compose:compose-bom:2024.12.01"))
    implementation("androidx.compose.ui:ui")
    implementation("androidx.compose.ui:ui-graphics")
    implementation("androidx.compose.ui:ui-tooling-preview")
    implementation("androidx.compose.foundation:foundation")
    implementation("androidx.compose.material3:material3")
    implementation("androidx.compose.material:material-icons-extended")
    debugImplementation("androidx.compose.ui:ui-tooling")

    implementation("androidx.core:core-ktx:1.13.1")
    implementation("androidx.core:core-splashscreen:1.2.0")
    implementation("androidx.activity:activity-compose:1.9.2")
    implementation("androidx.lifecycle:lifecycle-runtime-compose:2.8.5")
    implementation("androidx.lifecycle:lifecycle-viewmodel-compose:2.8.5")
    implementation("androidx.lifecycle:lifecycle-process:2.8.5")
    implementation("androidx.navigation:navigation-compose:2.8.3")
    implementation("androidx.datastore:datastore-preferences:1.1.1")
    implementation("androidx.browser:browser:1.8.0")
    implementation("androidx.work:work-runtime-ktx:2.9.1")

    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-android:1.9.0")
    implementation("org.jetbrains.kotlinx:kotlinx-serialization-json:1.8.0")
    implementation("com.squareup.retrofit2:retrofit:2.11.0")
    implementation("com.squareup.retrofit2:converter-kotlinx-serialization:2.11.0")
    implementation("com.squareup.okhttp3:okhttp:4.12.0")
    implementation("com.squareup.okhttp3:logging-interceptor:4.12.0")
    implementation("io.coil-kt:coil-compose:2.7.0")

    implementation("androidx.media3:media3-exoplayer:1.5.1")

    // Liquid Glass (refraction, blur and vibrancy for the floating navigation layer)
    implementation("io.github.kyant0:backdrop:2.0.0")

    // Sign-in
    implementation("com.vk.id:vkid:2.7.2")
    implementation("com.yandex.android:authsdk:3.2.1")
}
