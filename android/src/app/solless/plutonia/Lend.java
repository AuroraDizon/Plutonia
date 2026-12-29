package app.solless.plutonia;

import android.content.ContentProvider;
import android.content.ContentValues;
import android.database.Cursor;
import android.database.MatrixCursor;
import android.net.Uri;
import android.os.ParcelFileDescriptor;
import android.provider.OpenableColumns;
import android.webkit.MimeTypeMap;

import java.io.File;
import java.io.FileNotFoundException;
import java.util.List;

/* "Open in another app": that app may read one copy, in the cache, and nothing else. */
public class Lend extends ContentProvider {
    static Uri uri(File f) { return new Uri.Builder().scheme("content").authority("app.solless.plutonia.lend").appendPath(f.getParentFile().getName()).appendPath(f.getName()).build(); }
    static File dir(android.content.Context c) { return new File(c.getCacheDir(), "Plutonia open"); }

    File file(Uri u) throws FileNotFoundException {
        List<String> p = u.getPathSegments();
        if (p.size() != 2 || !p.get(0).equals("Plutonia open")) throw new FileNotFoundException();
        String n = p.get(1);
        if (n.contains("/") || n.equals("..") || n.equals(".")) throw new FileNotFoundException();
        File f = new File(dir(getContext()), n);
        if (!f.isFile()) throw new FileNotFoundException();
        return f;
    }
    static String type(String name) {
        String t = MimeTypeMap.getSingleton().getMimeTypeFromExtension(name.substring(name.lastIndexOf('.') + 1).toLowerCase(java.util.Locale.ROOT));
        return t == null ? "application/octet-stream" : t;
    }

    @Override public boolean onCreate() { return true; }
    @Override public String getType(Uri u) { return type(String.valueOf(u.getLastPathSegment())); }
    @Override public ParcelFileDescriptor openFile(Uri u, String mode) throws FileNotFoundException {
        if (!"r".equals(mode)) throw new FileNotFoundException();
        return ParcelFileDescriptor.open(file(u), ParcelFileDescriptor.MODE_READ_ONLY);
    }
    @Override public Cursor query(Uri u, String[] want, String s, String[] a, String o) {
        try {
            File f = file(u);
            if (want == null) want = new String[]{OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE};
            Object[] row = new Object[want.length];
            for (int i = 0; i < want.length; i++) row[i] = want[i].equals(OpenableColumns.DISPLAY_NAME) ? f.getName() : want[i].equals(OpenableColumns.SIZE) ? (Object) f.length() : null;
            MatrixCursor c = new MatrixCursor(want, 1);
            c.addRow(row);
            return c;
        } catch (FileNotFoundException e) { return null; }
    }
    @Override public Uri insert(Uri u, ContentValues v) { return null; }
    @Override public int delete(Uri u, String s, String[] a) { return 0; }
    @Override public int update(Uri u, ContentValues v, String s, String[] a) { return 0; }
}
