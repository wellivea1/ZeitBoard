package org.non24.planner.ui

import android.content.Context
import android.content.Intent

/** An app on this phone that can put nights into Health Connect. */
internal data class WatchApp(val name: String, val open: Intent)

// The manifest names the same ones, or Android would say none is here.
private val WRITERS = listOf(
    "com.fitbit.FitbitMobile", "com.garmin.android.apps.connectmobile", "com.sec.android.app.shealth", "com.ouraring.oura",
    "com.withings.wiscale2", "com.whoop.android", "com.huami.watch.hmwatchmanager", "com.xiaomi.wearable",
    "com.polar.polarflow", "com.urbandroid.sleep", "com.google.android.apps.fitness",
)

/** Those that are here, by the names they give themselves. */
internal fun watchApps(context: Context): List<WatchApp> = WRITERS.mapNotNull { packageName ->
    val open = context.packageManager.getLaunchIntentForPackage(packageName) ?: return@mapNotNull null
    appName(context, packageName)?.let { WatchApp(it, open) }
}

/** What an app calls itself, or nothing when Android does not let this one see it. */
internal fun appName(context: Context, packageName: String): String? = runCatching {
    val manager = context.packageManager
    manager.getApplicationLabel(manager.getApplicationInfo(packageName, 0)).toString()
}.getOrNull()
