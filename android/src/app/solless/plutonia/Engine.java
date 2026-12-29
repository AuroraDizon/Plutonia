package app.solless.plutonia;

import android.content.Context;
import android.net.ConnectivityManager;
import android.net.LinkProperties;
import android.net.Network;
import android.net.NetworkCapabilities;
import android.net.NetworkRequest;
import android.os.Build;
import android.util.Log;

import org.json.JSONArray;
import org.json.JSONObject;

import java.io.BufferedReader;
import java.io.File;
import java.io.IOException;
import java.io.InputStream;
import java.io.InputStreamReader;
import java.io.OutputStream;
import java.net.InetAddress;
import java.util.Map;
import java.util.TimeZone;

/*
 * Plutonia's own program, the same as in the Windows app (the Go files), started beside the window. It keeps the
 * files and does the talking; it only answers on this device, and only to a page that came in with its ticket.
 * The two write lines of JSON to each other (droid.go). When this app ends, its input closes and it ends too.
 */
class Engine {
    static final String TAG = "Plutonia";
    interface Ear { void hear(JSONObject o); void gone(); }

    static Engine one;
    static Ear ear;
    String url; // the first address, with a ticket that works once
    boolean used;
    private Process p;
    private OutputStream in;

    static synchronized Engine get(Context c) throws IOException {
        if (one == null) one = new Engine(c.getApplicationContext());
        return one;
    }

    private Engine(final Context c) throws IOException {
        File home = new File(c.getFilesDir(), "plutonia"), cache = c.getCacheDir();
        home.mkdirs();
        new File(home, "session.json").delete(); // an earlier one that was stopped
        for (String s : new String[]{"out", "in", "Plutonia open", "vault"}) Main.drop(new File(cache, s));
        ProcessBuilder b = new ProcessBuilder(c.getApplicationInfo().nativeLibraryDir + "/libplutonia.so", "-no-window",
            "-data", home.getPath(), "-documents", new File(cache, "out").getPath());
        Map<String, String> e = b.environment();
        e.put("HOME", c.getFilesDir().getPath());
        e.put("TMPDIR", cache.getPath());
        e.put("SSL_CERT_DIR", "/system/etc/security/cacerts");
        e.put("TZ", TimeZone.getDefault().getID());
        p = b.start();
        in = p.getOutputStream();
        say("dns", servers(c));
        listen(c);
        final InputStream err = p.getErrorStream();
        new Thread() { public void run() {
            try { BufferedReader r = new BufferedReader(new InputStreamReader(err, "UTF-8")); String l; while ((l = r.readLine()) != null) Log.w(TAG, l); } catch (IOException x) { /* it ended */ }
        } }.start();
        final BufferedReader out = new BufferedReader(new InputStreamReader(p.getInputStream(), "UTF-8"));
        url = out.readLine();
        if (url == null || !url.startsWith("http://127.0.0.1:")) { p.destroy(); throw new IOException("it didn't start: " + url); }
        new Thread() { public void run() {
            try {
                String l;
                while ((l = out.readLine()) != null) { Ear x = ear; if (x != null) try { x.hear(new JSONObject(l)); } catch (org.json.JSONException j) { Log.w(TAG, l); } }
            } catch (IOException x) { /* it ended */ }
            synchronized (Engine.class) { if (one == Engine.this) one = null; }
            Ear x = ear;
            if (x != null) x.gone();
        } }.start();
    }

    /* the page's address. The first time it brings the ticket; later its cookie is enough */
    synchronized String page() {
        if (!used) { used = true; return url; }
        return url.substring(0, url.indexOf('/', 8)) + "/";
    }
    String origin() { return url.substring(0, url.indexOf('/', 8)); }

    synchronized void say(String what, Object v) {
        try { in.write((new JSONObject().put(what, v).toString() + "\n").getBytes("UTF-8")); in.flush(); } catch (Exception e) { Log.w(TAG, e); }
    }

    // ---- Android tells only its own apps where names are looked up

    static JSONArray servers(Context c) {
        JSONArray a = new JSONArray();
        try {
            ConnectivityManager m = (ConnectivityManager) c.getSystemService(Context.CONNECTIVITY_SERVICE);
            Network n = m.getActiveNetwork();
            LinkProperties l = n == null ? null : m.getLinkProperties(n);
            if (l != null) for (InetAddress i : l.getDnsServers()) a.put(i.getHostAddress());
        } catch (Exception e) { Log.w(TAG, e); }
        return a;
    }

    private void listen(final Context c) {
        try {
            ConnectivityManager m = (ConnectivityManager) c.getSystemService(Context.CONNECTIVITY_SERVICE);
            m.registerNetworkCallback(new NetworkRequest.Builder().addCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET).removeCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN).build(), new ConnectivityManager.NetworkCallback() {
                void again() { if (one != Engine.this) return; JSONArray a = servers(c); if (a.length() > 0) say("dns", a); }
                @Override public void onAvailable(Network n) { again(); }
                @Override public void onLost(Network n) { again(); }
                @Override public void onLinkPropertiesChanged(Network n, LinkProperties l) { again(); }
            });
        } catch (Exception e) { Log.w(TAG, e); }
    }
}
