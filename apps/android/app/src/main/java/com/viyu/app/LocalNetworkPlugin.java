package com.viyu.app;

import android.Manifest;
import android.os.Build;
import com.getcapacitor.JSObject;
import com.getcapacitor.PermissionState;
import com.getcapacitor.Plugin;
import com.getcapacitor.PluginCall;
import com.getcapacitor.PluginMethod;
import com.getcapacitor.annotation.CapacitorPlugin;
import com.getcapacitor.annotation.Permission;
import com.getcapacitor.annotation.PermissionCallback;

/** Android 17 blocks connections to the local network until the user grants Nearby devices. */
@CapacitorPlugin(
    name = "LocalNetwork",
    permissions = @Permission(alias = LocalNetworkPlugin.ALIAS, strings = { Manifest.permission.ACCESS_LOCAL_NETWORK })
)
public class LocalNetworkPlugin extends Plugin {
    static final String ALIAS = "localNetwork";

    @PluginMethod
    public void request(PluginCall call) {
        // Older releases have no such permission: asking for it would report a denial while access is open.
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.CINNAMON_BUN || isGranted()) {
            resolve(call, true);
            return;
        }
        requestPermissionForAlias(ALIAS, call, "requested");
    }

    @PermissionCallback
    private void requested(PluginCall call) {
        resolve(call, isGranted());
    }

    private boolean isGranted() {
        return getPermissionState(ALIAS) == PermissionState.GRANTED;
    }

    private static void resolve(PluginCall call, boolean granted) {
        JSObject result = new JSObject();
        result.put("granted", granted);
        call.resolve(result);
    }
}
