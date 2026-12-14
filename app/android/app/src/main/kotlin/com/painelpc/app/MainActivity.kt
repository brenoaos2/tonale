package com.painelpc.app

import android.content.Context
import android.content.Intent
import android.net.Uri
import android.provider.Settings
import android.net.wifi.WifiManager
import android.os.Build
import androidx.core.content.FileProvider
import io.flutter.plugin.common.MethodCall
import java.io.File
import io.flutter.embedding.android.FlutterActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.MethodChannel

class MainActivity : FlutterActivity() {
    private var lock: WifiManager.MulticastLock? = null

    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)
        MethodChannel(flutterEngine.dartExecutor.binaryMessenger, "com.painelpc.app/settings")
            .setMethodCallHandler { call, result ->
                if (call.method == "openAppSettings") {
                    openSettings(); result.success(null)
                } else result.notImplemented()
            }
        MethodChannel(flutterEngine.dartExecutor.binaryMessenger, "com.painelpc.app/update")
            .setMethodCallHandler(::handleUpdate)
        MethodChannel(flutterEngine.dartExecutor.binaryMessenger, "com.painelpc.app/multicast")
            .setMethodCallHandler { call, result ->
                when (call.method) {
                    "acquire" -> guarded(result) { acquireLock() }
                    "release" -> guarded(result) { releaseLock() }
                    else -> result.notImplemented()
                }
            }
    }

    private fun handleUpdate(call: MethodCall, result: MethodChannel.Result) {
        when (call.method) {
            "build" -> result.success(installedBuild())
            "dir" -> result.success(File(cacheDir, "update").apply { mkdirs() }.path)
            "install" -> guarded(result) { install(File(call.arguments as String)) }
            else -> result.notImplemented()
        }
    }

    @Suppress("DEPRECATION")
    private fun installedBuild(): Long {
        val info = packageManager.getPackageInfo(packageName, 0)
        return if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) info.longVersionCode
        else info.versionCode.toLong()
    }

    // Sem a permissão de instalar, abre a tela que a concede; o app tenta de novo.
    private fun install(apk: File) {
        if (!packageManager.canRequestPackageInstalls()) {
            startActivity(Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,
                Uri.parse("package:$packageName")))
            return
        }
        val uri = FileProvider.getUriForFile(this, "$packageName.files", apk)
        startActivity(Intent(Intent.ACTION_VIEW)
            .setDataAndType(uri, "application/vnd.android.package-archive")
            .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION))
    }

    private fun guarded(result: MethodChannel.Result, block: () -> Unit) {
        try {
            block()
            result.success(null)
        } catch (e: Exception) {
            result.error("multicast", e.message, null)
        }
    }

    private fun openSettings() {
        val intent = Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS,
            Uri.parse("package:$packageName"))
        startActivity(intent)
    }

    private fun acquireLock() {
        if (lock?.isHeld == true) return
        val wifi = applicationContext.getSystemService(Context.WIFI_SERVICE) as WifiManager
        lock = wifi.createMulticastLock("painelpc-mdns").apply {
            setReferenceCounted(false)
            acquire()
        }
    }

    private fun releaseLock() {
        lock?.takeIf { it.isHeld }?.release()
        lock = null
    }

    override fun onDestroy() {
        releaseLock()
        super.onDestroy()
    }
}
