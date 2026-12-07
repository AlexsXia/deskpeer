package top.syngnat.deskpeer.host.privileged;

import android.os.ParcelFileDescriptor;
import android.view.Surface;

interface IPrivilegedHostService {
    String ping() = 1;
    int getUid() = 2;
    String getCapabilitiesJson() = 3;
    int[] getDisplayInfo() = 4;

    boolean startDisplay(in Surface surface, int width, int height, int dpi) = 5;
    boolean resizeDisplay(int width, int height, int dpi) = 6;
    void stopDisplay() = 7;

    boolean injectTouch(int action, int pointerCount, in int[] ids, in float[] xs, in float[] ys, in float[] pressures) = 8;
    boolean injectKey(int action, int keyCode, int metaState) = 9;
    boolean injectText(String text) = 10;
    boolean performSystemAction(String action) = 11;

    boolean setDisplayPowerMode(boolean screenOff) = 12;
    boolean isScreenOff() = 13;

    String getClipboard() = 14;
    boolean setClipboard(String text) = 15;

    ParcelFileDescriptor openAudioStream() = 16;
    void stopAudioStream() = 17;
    ParcelFileDescriptor openShellStream(int cols, int rows) = 18;
    void resizeShell(int cols, int rows) = 19;

    void destroy() = 16777114;
}
