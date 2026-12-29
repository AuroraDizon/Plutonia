"""Builds Plutonia.apk, on Windows or Linux. Needs Python 3, Go, a JDK (17 or newer) and, from Google's Android
SDK, the build tools (35) and platform android-35.

    python android/build.py --tools BUILD_TOOLS --platform android-35 --jdk JDK --keys FOLDER

--keys: the folder with key.jks and key.pass. They are only read. Without it the APK is signed with a
throwaway key, for trying it on an emulator: such an APK can't replace the real Plutonia.
--x86: also for an emulator on a PC.   
--debian: with the packages build.sh names instead of Google's tools; --platform is then a folder with Robolectric's
android-all jar from Maven Central, named android.jar.
"""
import argparse, glob, os, re, shutil, subprocess, sys, tempfile, zipfile

HERE = os.path.dirname(os.path.abspath(__file__))
TOP = os.path.dirname(HERE)
o = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
for n in ('tools', 'platform', 'jdk', 'keys'):
    o.add_argument('--' + n)
o.add_argument('--x86', action='store_true')
o.add_argument('--debian', action='store_true')
o.add_argument('--out', default=os.path.join(HERE, 'out', 'Plutonia.apk'))
o = o.parse_args()
if not o.debian and not (o.tools and o.platform and o.jdk):
    sys.exit(__doc__)
if o.jdk:
    os.environ['JAVA_HOME'] = o.jdk
EXE = '.exe' if os.name == 'nt' else ''
java = lambda n: os.path.join(o.jdk, 'bin', n + EXE) if o.jdk else n
tool = lambda n: os.path.join(o.tools, n + EXE) if o.tools else n
ANDROID = os.path.join(o.platform, 'android.jar') if o.platform else sys.exit('--platform: a folder with android.jar')
RES = ANDROID if o.tools else os.path.join(HERE, 'tools', 'android-34-res.jar')


def run(*a, **k):
    r = subprocess.run([str(x) for x in a], capture_output=True, text=True, **k)
    if r.returncode:
        sys.exit(f'{os.path.basename(str(a[0]))} failed:\n{(r.stdout + r.stderr)[-6000:]}')
    return r.stdout


work = tempfile.mkdtemp(prefix='plutonia-apk-')
try:
    j = lambda *p: os.path.join(work, *p)
    os.makedirs(os.path.dirname(os.path.abspath(o.out)), exist_ok=True)
    for d in ('gen', 'obj', 'dex'):
        os.makedirs(j(d))
    # Plutonia's own program. Android only runs programs that came with the app as "libraries".
    # Go needs Google's NDK for GOOS=android on 32-bit ARM; the plain Linux one runs there too.
    ABI = [('arm64-v8a', 'android', 'arm64', []), ('armeabi-v7a', 'linux', 'arm', ['-tags', 'droid'])] + ([('x86_64', 'linux', 'amd64', ['-tags', 'droid'])] if o.x86 else [])
    for abi, system, arch, tags in ABI:
        os.makedirs(j('lib', abi))
        run('go', 'build', *tags, '-trimpath', '-ldflags', '-s -w', '-o', j('lib', abi, 'libplutonia.so'), '.', cwd=TOP, env={**os.environ, 'CGO_ENABLED': '0', 'GOOS': system, 'GOARCH': arch, 'GOARM': '7'})
    run(tool('aapt2'), 'compile', '--dir', os.path.join(HERE, 'res'), '-o', j('res.zip'))
    run(tool('aapt2'), 'link', '-I', RES, '--manifest', os.path.join(HERE, 'AndroidManifest.xml'), '-o', j('app.apk'), '--java', j('gen'),
        '--auto-add-overlay', '--no-version-vectors', '-R', j('res.zip'))
    src = glob.glob(j('gen', '**', '*.java'), recursive=True) + glob.glob(os.path.join(HERE, 'src', '**', '*.java'), recursive=True)
    with open(j('src.txt'), 'w', encoding='utf8') as f:
        f.writelines('"' + s.replace('\\', '/') + '"\n' for s in src)
    run(java('javac'), '-nowarn', '-encoding', 'UTF-8', '-Xlint:-options', *(['-source', '8', '-target', '8', '-bootclasspath', ANDROID] if o.tools else ['--release', '8', '-classpath', ANDROID]), '-d', j('obj'), '@' + j('src.txt'))
    if o.tools:
        with zipfile.ZipFile(j('own.jar'), 'w') as z:
            for d, _, fs in os.walk(j('obj')):
                for f in fs:
                    z.write(os.path.join(d, f), os.path.relpath(os.path.join(d, f), j('obj')))
        MIN = re.search(r'minSdkVersion="(\d+)"', open(os.path.join(HERE, 'AndroidManifest.xml'), encoding='utf8').read())[1]
        run(java('java'), '-cp', os.path.join(o.tools, 'lib', 'd8.jar'), 'com.android.tools.r8.D8', '--release', '--min-api', MIN, '--lib', ANDROID, '--output', j('dex'), j('own.jar'))
    else:
        run('dalvik-exchange', '--dex', '--output=' + j('dex', 'classes.dex'), j('obj'))
    with zipfile.ZipFile(j('app.apk'), 'a', zipfile.ZIP_DEFLATED) as z:
        for f in sorted(os.listdir(j('dex'))):
            z.write(j('dex', f), f)
        for abi, *_ in ABI:
            z.write(j('lib', abi, 'libplutonia.so'), f'lib/{abi}/libplutonia.so')
    run(tool('zipalign'), '-f', '4', j('app.apk'), j('aligned.apk'))
    if o.keys:
        ks, pw = os.path.join(o.keys, 'key.jks'), open(os.path.join(o.keys, 'key.pass')).read().strip()
    else:
        ks, pw = j('try.jks'), 'throwaway'
        run(java('keytool'), '-genkeypair', '-keystore', ks, '-alias', 'try', '-keyalg', 'RSA', '-keysize', '2048', '-validity', '30', '-storepass', pw, '-keypass', pw, '-dname', 'CN=Try')
    os.environ['PLUTONIA_PASS'] = pw  # not on the command line, where other programs can see it
    sign = [java('java'), '-jar', os.path.join(o.tools, 'lib', 'apksigner.jar')] if o.tools else ['apksigner']
    run(*sign, 'sign', '--ks', ks, '--ks-pass', 'env:PLUTONIA_PASS', '--key-pass', 'env:PLUTONIA_PASS', '--out', o.out, j('aligned.apk'))
    print(run(*sign, 'verify', '--print-certs', o.out).strip())
    print(o.out, os.path.getsize(o.out))
finally:
    shutil.rmtree(work, ignore_errors=True)
