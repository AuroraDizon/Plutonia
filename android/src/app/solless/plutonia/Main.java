package app.solless.plutonia;

import android.app.Activity;
import android.content.ClipData;
import android.content.Intent;
import android.database.Cursor;
import android.graphics.Color;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.provider.DocumentsContract;
import android.provider.OpenableColumns;
import android.util.Log;
import android.view.View;
import android.view.WindowInsets;
import android.webkit.JavascriptInterface;
import android.webkit.RenderProcessGoneDetail;
import android.webkit.ValueCallback;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceRequest;
import android.webkit.WebResourceResponse;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.FrameLayout;

import org.json.JSONArray;
import org.json.JSONObject;

import java.io.ByteArrayInputStream;
import java.io.File;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.util.ArrayList;
import java.util.List;

/*
 * Plutonia for Android: a window for the pages in web/, which Plutonia's own program serves (Engine.java). This
 * class does what only an app can: choosing files and folders, handing a file to another app, and updates.
 */
public class Main extends Activity implements Engine.Ear {
    static final String TAG = "Plutonia";
    static final int PICK = 1, SAVE = 2, TREE = 3;

    WebView web;
    FrameLayout root;
    Engine engine;
    ValueCallback<Uri[]> chosen;
    File saving; // waits for a place to be chosen
    long started;
    final java.util.concurrent.ExecutorService pool = java.util.concurrent.Executors.newCachedThreadPool();

    @Override protected void onCreate(Bundle saved) {
        super.onCreate(saved);
        int dark = Color.parseColor("#0c0705");
        getWindow().setStatusBarColor(dark);
        getWindow().setNavigationBarColor(dark);
        root = new FrameLayout(this);
        root.setBackgroundColor(dark);
        // Android 15 draws every app under the bars and the keyboard: keep the page clear of them
        if (Build.VERSION.SDK_INT >= 35) root.setOnApplyWindowInsetsListener(new View.OnApplyWindowInsetsListener() {
            public WindowInsets onApplyWindowInsets(View v, WindowInsets in) {
                v.setPadding(in.getSystemWindowInsetLeft(), in.getSystemWindowInsetTop(), in.getSystemWindowInsetRight(), in.getSystemWindowInsetBottom());
                return in.consumeSystemWindowInsets();
            }
        });
        setContentView(root);
        Engine.ear = this;
        begin();
        if (saved == null) takeIntent(getIntent());
    }

    /* the program first (a moment, so not on this thread), then the page */
    void begin() {
        started = System.currentTimeMillis();
        pool.execute(new Runnable() { public void run() {
            Engine e = null;
            try { e = Engine.get(Main.this); } catch (Exception x) { Log.e(TAG, "start", x); }
            final Engine got = e;
            runOnUiThread(new Runnable() { public void run() {
                if (isDestroyed()) return;
                if (got == null) { sorry(); return; }
                synchronized (Main.this) { engine = got; Main.this.notifyAll(); }
                openPage();
            } });
        } });
    }

    void sorry() {
        android.widget.TextView t = new android.widget.TextView(this);
        t.setText("Plutonia Archive couldn’t start. Close it and open it again. If that doesn’t help, install it again over this one: your bibles stay.");
        t.setTextColor(Color.parseColor("#f0e2c6"));
        t.setTextSize(18);
        t.setPadding(60, 160, 60, 60);
        root.removeAllViews();
        root.addView(t);
    }

    void openPage() {
        if (web != null) { root.removeView(web); web.destroy(); }
        web = new WebView(this);
        web.setBackgroundColor(Color.parseColor("#0c0705"));
        web.setOverScrollMode(View.OVER_SCROLL_NEVER);
        WebSettings s = web.getSettings();
        s.setJavaScriptEnabled(true);
        s.setAllowFileAccess(false);
        s.setAllowContentAccess(false);
        s.setSupportZoom(false);
        s.setTextZoom(100); // the page is laid out for its own letter sizes
        s.setMediaPlaybackRequiresUserGesture(false);
        web.addJavascriptInterface(new Bridge(), "PlutoniaAndroid");
        web.setWebViewClient(new Client());
        web.setWebChromeClient(new WebChromeClient() {
            @Override public boolean onShowFileChooser(WebView v, ValueCallback<Uri[]> cb, FileChooserParams params) {
                if (chosen != null) chosen.onReceiveValue(null);
                chosen = cb;
                boolean pictures = false;
                for (String t : params.getAcceptTypes()) pictures |= t.startsWith("image/");
                Intent i = new Intent(Intent.ACTION_OPEN_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE).setType(pictures ? "image/*" : "*/*");
                i.putExtra(Intent.EXTRA_ALLOW_MULTIPLE, params.getMode() == FileChooserParams.MODE_OPEN_MULTIPLE);
                try { startActivityForResult(i, PICK); } catch (Exception e) { chosen = null; return false; }
                return true;
            }
        });
        root.removeAllViews();
        root.addView(web, new FrameLayout.LayoutParams(-1, -1));
        web.loadUrl(engine.page());
    }

    class Client extends WebViewClient {
        boolean ours(Uri u) { return (u.getScheme() + "://" + u.getAuthority()).equals(engine.origin()); }
        /* nothing in the page may come from anywhere else */
        @Override public WebResourceResponse shouldInterceptRequest(WebView view, WebResourceRequest req) {
            Uri u = req.getUrl();
            return "blob".equals(u.getScheme()) || "data".equals(u.getScheme()) || ours(u) ? null : new WebResourceResponse("text/plain", "utf-8", 403, "Forbidden", null, new ByteArrayInputStream(new byte[0]));
        }
        /* a link to the web opens in the browser */
        @Override @SuppressWarnings("deprecation") public boolean shouldOverrideUrlLoading(WebView v, String url) {
            Uri u = Uri.parse(url);
            if (ours(u)) return false;
            if (String.valueOf(u.getScheme()).matches("https?|mailto")) try { startActivity(new Intent(Intent.ACTION_VIEW, u)); } catch (Exception e) { Log.w(TAG, e); }
            return true;
        }
        /* Android stopped the page, usually because memory ran out: open it again (what was written is on disk) */
        public boolean onRenderProcessGone(WebView v, RenderProcessGoneDetail d) {
            if (v == web) { root.removeView(web); web.destroy(); web = null; openPage(); }
            return true;
        }
    }

    void js(final String s) { runOnUiThread(new Runnable() { public void run() { if (web != null) web.evaluateJavascript(s, null); } }); }
    void toast(String t) { js("App.toast(" + JSONObject.quote(t) + ")"); }

    class Bridge { // the page calls these from a thread of its own
        @JavascriptInterface public void find(final int id) { pool.execute(new Runnable() { public void run() { js("netDone(" + id + "," + Find.servers(47931) + ")"); } }); }
        /* a newer version from the home server or GitHub (Fresh.java) */
        @JavascriptInterface public void fresh(final int id, final String at, final boolean github) { pool.execute(new Runnable() { public void run() { js("netDone(" + id + "," + Fresh.look(Main.this, at, github) + ")"); } }); }
        @JavascriptInterface public void copy(final String t) { runOnUiThread(new Runnable() { public void run() { ((android.content.ClipboardManager) getSystemService(CLIPBOARD_SERVICE)).setPrimaryClip(ClipData.newPlainText("Plutonia Archive", t)); } }); }
        /* the invitation, straight into a chat */
        @JavascriptInterface public void send(final String t) { runOnUiThread(new Runnable() { public void run() { try { startActivity(Intent.createChooser(new Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_TEXT, t), null)); } catch (Exception e) { Log.w(TAG, e); } } }); }
        @JavascriptInterface public String freshInstall() { return Fresh.install(Main.this); }
    }

    // ---- what Plutonia's program asks for (droid.go)

    @Override public void hear(final JSONObject o) { runOnUiThread(new Runnable() { public void run() {
        try {
            if (o.has("open")) {
                File f = new File(o.getString("open"));
                Uri u = Lend.uri(f);
                Intent i = new Intent(Intent.ACTION_VIEW).setDataAndType(u, Lend.type(f.getName())).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION);
                startActivity(Intent.createChooser(i, null));
            } else if (o.has("save")) {
                saving = new File(o.getString("save"));
                startActivityForResult(new Intent(Intent.ACTION_CREATE_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE).setType(Lend.type(saving.getName())).putExtra(Intent.EXTRA_TITLE, saving.getName()), SAVE);
            } else if (o.has("pick")) startActivityForResult(new Intent(Intent.ACTION_OPEN_DOCUMENT_TREE), TREE);
        } catch (Exception e) {
            Log.w(TAG, e);
            if (o.has("pick")) engine.say("picked", "");
            toast("There’s no app on this device for that.");
        }
    } }); }

    @Override public void gone() { runOnUiThread(new Runnable() { public void run() {
        if (isDestroyed()) return;
        engine = null;
        if (System.currentTimeMillis() - started < 10000) sorry(); else begin(); // not again and again
    } }); }

    @Override protected void onActivityResult(int req, int code, Intent data) {
        final Uri u = code == RESULT_OK && data != null ? data.getData() : null;
        if (req == SAVE) {
            final File f = saving;
            saving = null;
            if (f == null) return;
            pool.execute(new Runnable() { public void run() {
                try { if (u != null) { pour(new FileInputStream(f), getContentResolver().openOutputStream(u, "wt")); toast("Saved."); } }
                catch (Exception e) { Log.w(TAG, e); toast("It couldn’t be saved there."); }
                finally { f.delete(); }
            } });
            return;
        }
        if (req == TREE) {
            final Engine e = engine;
            if (e == null) return;
            if (u == null) { e.say("picked", ""); return; }
            toast("Reading the folder");
            pool.execute(new Runnable() { public void run() {
                String at = "";
                try { at = copyTree(u); } catch (Exception x) { Log.w(TAG, x); toast("That folder couldn’t be read."); }
                e.say("picked", at);
            } });
            return;
        }
        if (req != PICK || chosen == null) { super.onActivityResult(req, code, data); return; }
        Uri[] out = null;
        if (code == RESULT_OK && data != null) {
            ClipData c = data.getClipData();
            if (c != null) { out = new Uri[c.getItemCount()]; for (int i = 0; i < out.length; i++) out[i] = c.getItemAt(i).getUri(); }
            else if (u != null) out = new Uri[]{u};
        }
        chosen.onReceiveValue(out);
        chosen = null;
    }

    /* a folder of notes: Android only lends it file by file, so it's copied, and read from there */
    String copyTree(Uri tree) throws IOException {
        File all = new File(getCacheDir(), "vault");
        drop(all);
        String id = DocumentsContract.getTreeDocumentId(tree), name = id.substring(Math.max(id.lastIndexOf('/'), id.lastIndexOf(':')) + 1);
        File to = new File(all, clean(name.isEmpty() ? "Notes" : name));
        copyInto(tree, id, to, 0);
        return to.getPath();
    }
    void copyInto(Uri tree, String id, File to, int deep) throws IOException {
        if (deep > 40 || !to.isDirectory() && !to.mkdirs()) throw new IOException("can't make " + to);
        Cursor c = getContentResolver().query(DocumentsContract.buildChildDocumentsUriUsingTree(tree, id), new String[]{"document_id", "_display_name", "mime_type", "last_modified"}, null, null, null);
        if (c == null) throw new IOException("no answer");
        try {
            while (c.moveToNext()) {
                String name = c.getString(1);
                if (name == null || name.startsWith(".")) continue; // settings and the bin of the notes app
                File f = new File(to, clean(name));
                if (DocumentsContract.Document.MIME_TYPE_DIR.equals(c.getString(2))) { copyInto(tree, c.getString(0), f, deep + 1); continue; }
                try { pour(getContentResolver().openInputStream(DocumentsContract.buildDocumentUriUsingTree(tree, c.getString(0))), new FileOutputStream(f)); } catch (IOException e) { Log.w(TAG, name, e); f.delete(); continue; }
                if (!c.isNull(3) && c.getLong(3) > 0) f.setLastModified(c.getLong(3));
            }
        } finally { c.close(); }
    }

    static String clean(String n) { n = n.replaceAll("[/\\\\\\x00-\\x1f]", "_"); return n.equals(".") || n.equals("..") || n.isEmpty() ? "_" : n; }
    static void drop(File f) { File[] l = f.listFiles(); if (l != null) for (File x : l) drop(x); f.delete(); }
    static void pour(InputStream in, OutputStream out) throws IOException {
        if (in == null || out == null) throw new IOException("can't be read or written");
        try { copy(in, out); } finally { in.close(); out.close(); }
    }
    static void copy(InputStream in, OutputStream out) throws IOException { byte[] b = new byte[1 << 16]; int n; while ((n = in.read(b)) > 0) out.write(b, 0, n); }

    // ---- files that other apps share with Plutonia

    void takeIntent(Intent i) {
        if (i == null || (i.getFlags() & Intent.FLAG_ACTIVITY_LAUNCHED_FROM_HISTORY) != 0) return;
        final List<Uri> uris = new ArrayList<Uri>();
        try {
            if (Intent.ACTION_SEND.equals(i.getAction())) uris.add((Uri) i.getParcelableExtra(Intent.EXTRA_STREAM));
            else if (Intent.ACTION_SEND_MULTIPLE.equals(i.getAction())) { ArrayList<Uri> l = i.getParcelableArrayListExtra(Intent.EXTRA_STREAM); if (l != null) uris.addAll(l); }
        } catch (Exception e) { Log.w(TAG, e); }
        for (int k = uris.size() - 1; k >= 0; k--) { // never a file path, which could name one of Plutonia's own files
            Uri u = uris.get(k);
            if (u == null || !"content".equals(u.getScheme()) || "app.solless.plutonia.lend".equals(u.getAuthority())) uris.remove(k);
        }
        if (uris.isEmpty()) return;
        pool.execute(new Runnable() { public void run() {
            Engine e;
            synchronized (Main.this) { try { for (int k = 0; engine == null && k < 40; k++) Main.this.wait(500); } catch (InterruptedException x) { return; } e = engine; }
            if (e == null) return; // it clears the cache as it starts, so only now
            JSONArray got = new JSONArray();
            for (Uri u : uris) try {
                String name = null;
                Cursor c = getContentResolver().query(u, new String[]{OpenableColumns.DISPLAY_NAME}, null, null, null);
                if (c != null) try { if (c.moveToFirst() && !c.isNull(0)) name = c.getString(0); } finally { c.close(); }
                if (name == null) name = "Shared";
                if (name.lastIndexOf('.') < 1) { String x = android.webkit.MimeTypeMap.getSingleton().getExtensionFromMimeType(getContentResolver().getType(u)); if (x != null) name += "." + x; }
                File dir = new File(getCacheDir(), "in/" + System.nanoTime());
                dir.mkdirs();
                File f = new File(dir, clean(name));
                pour(getContentResolver().openInputStream(u), new FileOutputStream(f));
                got.put(f.getPath());
            } catch (Exception x) { Log.w(TAG, x); }
            if (got.length() > 0) e.say("in", got);
        } });
    }

    @Override protected void onNewIntent(Intent i) { super.onNewIntent(i); setIntent(i); takeIntent(i); }

    // ---- leaving and coming back

    @Override protected void onPause() { js("window.plutoniaHide && plutoniaHide()"); super.onPause(); }
    @Override protected void onDestroy() { if (Engine.ear == this) Engine.ear = null; if (web != null) { root.removeView(web); web.destroy(); web = null; } super.onDestroy(); }

    @Override public void onBackPressed() {
        if (web == null) { moveTaskToBack(true); return; }
        web.evaluateJavascript("window.plutoniaBack ? plutoniaBack() : false", new ValueCallback<String>() {
            public void onReceiveValue(String v) { if (!"true".equals(v)) moveTaskToBack(true); }
        });
    }
}
