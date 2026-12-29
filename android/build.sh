#!/bin/bash
# Builds Plutonia.apk on Debian or Ubuntu, with their own packages. On Windows, or with Google's tools: build.py.
#   sudo apt install aapt aapt2 apksigner zipalign dalvik-exchange default-jdk
# and Robolectric's android-all jar from Maven Central, saved as FOLDER/android.jar:   build.sh --platform FOLDER
python3 "$(dirname "$0")/build.py" --debian "$@"
