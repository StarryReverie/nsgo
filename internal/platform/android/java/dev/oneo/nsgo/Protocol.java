package dev.oneo.nsgo;

import java.io.DataInputStream;
import java.io.DataOutputStream;
import java.io.EOFException;
import java.io.IOException;
import java.nio.charset.StandardCharsets;

/**
 * The pipe protocol between the runtime and the app's Go process: messages
 * of a type byte, a big-endian length and a payload. Kept in sync with
 * internal/platform/android/android.go, whose writers define each payload.
 */
final class Protocol {
    /** Bounds an allocation before reading a frame, including images and font data; Go refuses a longer message before writing it (maxMessage in protocol.go). */
    static final int MAX_MESSAGE_SIZE = 64 * 1024 * 1024;

    static final class Message {
        final int kind;
        final byte[] payload;

        Message(int kind, byte[] payload) {
            this.kind = kind;
            this.payload = payload;
        }
    }

    static final int BULK_CHUNK = 32 * 1024;
    static final int BULK_HEADER = 9;

    /** Holds an image, font or mount batch while unrelated wire messages pass its fragments. */
    static final class BulkReader {
        private int kind;
        private byte[] data;
        private int received;

        void end() throws IOException {
            if (data != null) throw invalidMessage("incomplete bulk message");
        }

        Message read(DataInputStream in, int length) throws IOException {
            if (length <= BULK_HEADER || length > BULK_HEADER + BULK_CHUNK) {
                throw invalidMessage("invalid bulk fragment length");
            }
            int next, size, offset;
            try {
                next = in.readUnsignedByte();
                size = in.readInt();
                offset = in.readInt();
            } catch (EOFException e) {
                throw invalidMessage("incomplete bulk fragment header");
            }
            length -= BULK_HEADER;
            if (next != IMAGE && next != CANVAS_IMAGE && next != FONT_DATA && next != PIXEL_FRAME && next != BATCH) {
                throw invalidMessage("unexpected bulk message kind " + next);
            }
            if (size <= BULK_CHUNK || size > MAX_MESSAGE_SIZE || offset < 0 || offset > size - length) {
                throw invalidMessage("invalid bulk message size or offset");
            }
            if (data == null && offset == 0) {
                kind = next;
                data = new byte[size];
            }
            if (data == null || next != kind || size != data.length || offset != received) {
                throw invalidMessage("out-of-order bulk fragment");
            }
            // Read directly into the completed message's storage. Pixel
            // frames take this path on every animation frame.
            try {
                in.readFully(data, offset, length);
            } catch (EOFException e) {
                throw invalidMessage("incomplete bulk fragment payload");
            }
            received += length;
            if (received < size) return null;
            Message complete = new Message(kind, data);
            data = null;
            received = 0;
            return complete;
        }
    }

    /** Reads Go's next wire frame, or null at a clean end of the pipe. */
    static Message readMessage(DataInputStream in) throws IOException {
        return readMessage(in, null);
    }

    /** Delivers a completed transfer or any ordinary messages that pass it. */
    static Message readMessage(DataInputStream in, BulkReader bulk) throws IOException {
        for (;;) {
            int kind = in.read();
            if (kind == -1) return null;

            if (kind < BATCH || kind > EXTENDED) throw invalidMessage("unexpected message kind " + kind);

            int length;
            try {
                length = in.readInt();
            } catch (EOFException e) {
                throw invalidMessage("incomplete message header");
            }
            if (length < 0 || length > MAX_MESSAGE_SIZE) {
                throw invalidMessage("message length " + Integer.toUnsignedLong(length) + " exceeds " + MAX_MESSAGE_SIZE + " bytes");
            }
            int extended = -1;
            if (kind == EXTENDED) {
                if (length == 0) throw invalidMessage("extended message without its kind");
                try {
                    extended = in.readUnsignedByte();
                } catch (EOFException e) {
                    throw invalidMessage("incomplete message payload (expected " + length + " bytes)");
                }
                if (!isExtended(extended)) throw invalidMessage("unexpected extended message kind " + extended);
                // A bulk fragment is read straight into the transfer's storage; an empty EXT_BULK is the hello NsgoView answers.
                if (extended == EXT_BULK && length > 1 && bulk != null) {
                    Message message = bulk.read(in, length - 1);
                    if (message == null) continue;
                    return message;
                }
            }
            byte[] payload = new byte[length];
            int start = 0;
            if (extended >= 0) {
                payload[0] = (byte) extended;
                start = 1;
            }
            try {
                in.readFully(payload, start, length - start);
            } catch (EOFException e) {
                throw invalidMessage("incomplete message payload (expected " + length + " bytes)");
            }
            return new Message(kind, payload);
        }
    }

    /** Whether Go writes extended messages of this kind: each EXT_* constant has its case. */
    static boolean isExtended(int kind) {
        switch (kind) {
            case EXT_AUDIO_FILE:
                return true;
            case EXT_DISCOVERY:
            case EXT_SURFACE_RESET:
            case EXT_KEY_REPLY:
            case EXT_PLAY_UPDATE:
                return true;
            case EXT_ASSET_READ:
                return true;
            case EXT_FRAME_RATE:
                return true;
            case EXT_GAME_SERVICES:
                return true;
            case EXT_DOWNLOAD:
                return true;
            case EXT_GPU_FRAME:
                return true;
            case EXT_GEOMETRY:
                return true;
            case EXT_AUDIO_OUTPUT:
                return true;
            case EXT_BULK:
                return true;
            case EXT_CLOUD_STORAGE:
                return true;
            case EXT_DATA_SYNC:
                return true;
            case EXT_NOW_PLAYING:
                return true;
            case EXT_AGE_SIGNALS:
                return true;
            case EXT_ATTEST:
                return true;
            case EXT_TRIM_MEMORY:
                return true;
            case EXT_AUDIO_OBSERVE:
                return true;
            case EXT_ENGINE_HANDSHAKE:
                return true;
            case EXT_PURCHASE:
                return true;
            case EXT_CLIPBOARD:
                return true;
            case EXT_BACKGROUND_REFRESH:
                return true;
            case EXT_APP_SHORTCUTS:
                return true;
            case EXT_CAMERA:
                return true;
            case EXT_NOTIFICATION:
                return true;
            case EXT_VOICE:
                return true;
            case EXT_VIDEO_FRAME:
                return true;
            default:
                return false;
        }
    }

    private static IOException invalidMessage(String reason) {
        return new IOException("NSGo pipe: " + reason + "; stdout is reserved for the runtime protocol; " +
                "write logs to stderr and call nsgotest.Main or nsgotest.MainFunc from TestMain when testing");
    }

    // Go to Java.
    static final int BATCH = 1;
    static final int RELEASE = 5;
    static final int IMAGE = 6;
    static final int CANVAS_IMAGE = 8;
    static final int FONTS = 9;
    static final int TEST = 10;
    static final int HOST_CALL = 11;
    /** Requests a frame from the surface named by its ID, or the first surface without a payload. */
    static final int WANT_FRAME = 13;
    static final int FONT_DATA = 14;
    static final int FOLDER = 15;
    static final int FETCH = 16;
    /** Starts, updates or ends a Live Activity: JSON (LiveUpdates). */
    static final int LIVE_UPDATE = 17;
    /** Starts or stops a recording or asks for the microphone: JSON (RecordingService). */
    static final int RECORDING = 18;
    /** Reads, writes or deletes a secret: its number, a SECRET_* op, the service, the account and the value (Secrets). */
    static final int SECRET = 19;
    /** Sets, lists or clears the web views' cookies and storage: the surface, the request's count and a COOKIES_* op, then for COOKIES_ADD each cookie's URL and Set-Cookie value, for COOKIES_LIST the URL (webcookie.go). */
    static final int COOKIES = 20;
    /** Starts or stops the code scanner: the surface, the request's count and a SCAN_START or SCAN_STOP (scan.go, Scanner). */
    static final int SCAN = 21;
    /** A bitmap of the next batch: item index, key, width, height and premultiplied RGBA bytes. */
    static final int PIXEL_FRAME = 22;

    /** The requesting surface, the request's count and the app's data directory. */
    static final int DISK_SPACE = 23;
    /** Starts frame sampling (with or without a visible panel), or updates the panel. */
    static final int PERF_PANEL = 24;

    /** The shader programs no view draws any more: their count, then each one's number (ShaderNode.release). */
    static final int SHADER_RELEASE = 25;

    /** A correlated text request: request ID and operation. */
    static final int TEXT_REQUEST = 26;
    /** Starts or stops rumble on a game controller: device id, lowFreq, highFreq, durationMs (gamepad.go, Gamepads). */
    static final int GAMEPAD_RUMBLE = 27;

    /** A message of an extended kind: an EXT_* byte, then that message's payload, which NsgoView.extended reads. The kinds stop here so that stray text on stdout is refused rather than read as a message; new Go-to-Java messages are extended kinds. */
    static final int EXTENDED = 31;
    /** The environment's third capability byte's bit for a runtime that reads EXTENDED messages (capExtendedMessages in protocol.go): Go sends none to a runtime without it, which would refuse them as a corrupt pipe. */
    static final int CAP_EXTENDED_MESSAGES = 1;
    /** The third capability byte's bit for a runtime that plays sounds and players (Audio.java), capAudio in protocol.go. */
    static final int CAP_AUDIO = 2;
    /** The third capability byte's bit for a device and runtime that recognize speech (Speech.java), capSpeech in protocol.go. */
    static final int CAP_SPEECH = 8;
    /** The third capability byte's bit for a device that runs the OpenGL ES 3.0 GPU view (GpuView, capGPU in protocol.go). */
    static final int CAP_GPU = 4;

    // Extended kinds, the first byte of an EXTENDED message, kept in sync with android.go's ext* constants: each is EXT_NAME = n with n from 1 up, and has its case in isExtended.
    /** A staged audio file, or a failure: surface, object, path, error code and message (audio.go, Audio.file). */
    static final int EXT_AUDIO_FILE = 2;
    /** Starts or stops DNS-SD on a surface (Discovery): surface, request count, then a DISCOVERY_* operation and its service. */
    static final int EXT_DISCOVERY = 10;
    static final int DISCOVERY_ADVERTISE = 1;
    static final int DISCOVERY_BROWSE = 2;
    static final int DISCOVERY_STOP = 3;
    /** The environment's third capability byte's bit for a runtime that runs Discovery (capDiscoverServices in protocol.go). */
    static final int CAP_DISCOVER_SERVICES = 32;
    /** The environment's fourth capability byte's bit for a runtime that reads the scoped sensor kinds and commands, fitness and precise-location requests included (capExtendedSensors in protocol.go). */
    static final int CAP_EXTENDED_SENSORS = 1;
    /** The environment's fourth capability byte's bit for a runtime that reads ITEM_AUTH_SESSION and opens Custom Tabs for it (capAuthSession in protocol.go); Go sends the item only to a runtime that sets it. */
    static final int CAP_AUTH_SESSION = 2;
    /** The fourth capability byte's bit for a runtime that answers native video PiP commands (VideoPictureInPicture, capVideoPiP in protocol.go). */
    static final int CAP_VIDEO_PIP = 4;
    /** The fourth capability byte's bit for a runtime that reads ITEM_CAPTURE and answers it with CAPTURE_REPLY (capCapture in protocol.go); Go sends the item only to a runtime that sets it. */
    static final int CAP_CAPTURE = 8;
    /** The fourth capability byte's bit for a runtime that keeps opened document descriptors across FOLDER_OPEN, FOLDER_READ_HANDLE and FOLDER_CLOSE (capFolderHandles in protocol.go); Go opens handles only on a runtime that sets it. */
    static final int CAP_FOLDER_HANDLES = 16;
    /** The fourth capability byte's bit for a runtime that supports persistent directory grants: PICK_DIR_PERSIST on ITEM_PICK_DIRECTORIES and FOLDER_REOPEN / FOLDER_RELEASE on FOLDER (capFolderPersist in protocol.go). */
    static final int CAP_FOLDER_PERSIST = 32;
    /** The fourth capability byte's bit for a runtime that honors FETCH_NO_REDIRECT in Downloads.java without following redirects (capFetchNoRedirect in protocol.go). */
    static final int CAP_FETCH_NO_REDIRECT = 64;
    /** The fourth capability byte's bit for a runtime that reads EXT_DATA_SYNC and runs DataSyncService (capDataSync in protocol.go); Go sends EXT_DATA_SYNC only to a runtime that sets it. */
    static final int CAP_DATA_SYNC = 128;
    /** The fifth capability byte's bit for a runtime that reads a web view's subresource policy after its headers and refuses what it does not allow (capWebSubresources in protocol.go); Go sends a policy only to a runtime that sets it. */
    static final int CAP_WEB_SUBRESOURCES = 2;
    /** The fifth capability byte's bit for a runtime that reads WEB_SNAPSHOT and answers it with CAPTURE_REPLY (capWebSnapshot in protocol.go); Go sends the command only to a runtime that sets it. */
    static final int CAP_WEB_SNAPSHOT = 1;
    /** A full native tree follows: surface ID and its attachment generation (ViewAttachment). */
    static final int EXT_SURFACE_RESET = 11;
    /** Answers a PHYSICAL_KEY down that asked: surface, request and whether the focused view consumed it (HardwareKeys). */
    static final int EXT_KEY_REPLY = 12;
    /** Asks Google Play to offer an update: surface and request count. */
    static final int EXT_PLAY_UPDATE = 13;
    /** Carries out a cloud storage command for package cloud: JSON (CloudStorage), answered by CLOUD_STORAGE_REPORT. */
    static final int EXT_CLOUD_STORAGE = 14;
    /** Process-wide dataSync foreground service command: JSON (DataSyncService), answered by DATA_SYNC_REPORT. */
    static final int EXT_DATA_SYNC = 15;
    /** Publishes or clears Now Playing metadata, artwork and supported commands (NowPlaying, nowplaying.go). */
    static final int EXT_NOW_PLAYING = 16;
    /** Requests the user's age signals through Play's Age Signals reflection hook (AgeSignals), answered by AGE_SIGNALS_REPLY. */
    static final int EXT_AGE_SIGNALS = 17;
    /** A JSON command for package attest to the Play Integrity hook (Attestation), answered by ATTEST_REPORT. */
    static final int EXT_ATTEST = 18;
    /** Drops unkept entries from the runtime's canvas image cache after memory pressure handlers return. */
    static final int EXT_TRIM_MEMORY = 19;
    /** Starts observing audio route changes, interruptions and other-app music state on a surface (audio.go, Audio.observe). */
    static final int EXT_AUDIO_OBSERVE = 20;
    /** Answers ENGINE_HANDSHAKE with negotiated protocol version, feature bitmap or rejection reason (handshake.go). */
    static final int EXT_ENGINE_HANDSHAKE = 21;
    /** Carries an in-app purchase request as JSON to the embedded host's NsgoBillingBridge (purchases.go, Purchases), answered by PURCHASE_REPLY. */
    static final int EXT_PURCHASE = 22;
    /** Puts text on the clipboard, marked sensitive or not, or clears it if it still holds the text this runtime last put there (Services.setClipboardText, clipboard.go); sent where FEAT_CLIPBOARD was negotiated. */
    static final int EXT_CLIPBOARD = 23;
    /** EXT_CLIPBOARD's operations (clipboardSet and clipboardClear in clipboard.go). */
    static final int CLIPBOARD_SET = 1;
    static final int CLIPBOARD_CLEAR = 2;
    /** A JSON command for BackgroundRefreshService: a schedule, its cancel, a notification shown without a view or a run's end (background.go), answered by BACKGROUND_REFRESH. */
    static final int EXT_BACKGROUND_REFRESH = 24;
    /** Replaces dynamic launcher shortcuts through ShortcutManager as JSON (shortcuts.go, Shortcuts), answered by APP_SHORTCUTS_REPLY. */
    static final int EXT_APP_SHORTCUTS = 25;
    /** Binary camera device-list, stream-start, stream-stop and frame-credit commands for package camera (camera.go, CameraStream), answered by CAMERA_REPORT. */
    static final int EXT_CAMERA = 26;
    /** Shows or schedules a notification carrying an optional encoded image (notifications.go, Notifications), gated on CAP_NOTIFICATION_IMAGE. */
    static final int EXT_NOTIFICATION = 27;
    /** Full-duplex voice I/O control and playback PCM frames for package audio/voice (voice_android.go, VoiceSession), answered by VOICE_REPORT. */
    static final int EXT_VOICE = 28;
    /** Asks for a video frame for core.ExtractVideoFrame (VideoFrame): request ID, position in milliseconds, maximum edge and path, answered by VIDEO_FRAME_REPLY. */
    static final int EXT_VIDEO_FRAME = 29;

    // Engine protocol version handshake constants (kept in sync with handshake.go).
    static final int PROTOCOL_VERSION = 2;
    static final int PROTOCOL_MIN_VERSION = 1;
    static final int HANDSHAKE_ACCEPTED = 0;
    static final int HANDSHAKE_REJECTED = 1;
    /** Base surface ID allocated by Java (NsgoEngine) for independent attached NsgoView surfaces. */
    static final int SURFACE_CLIENT_BASE = 0x40000000;
    static final long FEAT_EXTENDED_MESSAGES = 1L << 0;
    static final long FEAT_BULK_TRANSFER = 1L << 1;
    static final long FEAT_MULTI_SURFACE = 1L << 2;
    static final long FEAT_GENERATION_FENCING = 1L << 3;
    static final long FEAT_PROCESS_CHANNEL = 1L << 4;
    static final long FEAT_NATIVE_CHECKPOINT = 1L << 5;
    static final long FEAT_TEXT_BATCH = 1L << 6;
    static final long FEAT_CLIPBOARD = 1L << 7;
    static final long FEAT_APP_SHORTCUTS = 1L << 8;
    /** Reads EXT_VIDEO_FRAME and answers with VIDEO_FRAME_REPLY (featVideoFrames in handshake.go). */
    static final long FEAT_VIDEO_FRAMES = 1L << 9;
    static final long SUPPORTED_FEATURES = FEAT_EXTENDED_MESSAGES | FEAT_BULK_TRANSFER | FEAT_MULTI_SURFACE
            | FEAT_GENERATION_FENCING | FEAT_PROCESS_CHANNEL | FEAT_NATIVE_CHECKPOINT | FEAT_TEXT_BATCH | FEAT_CLIPBOARD
            | FEAT_APP_SHORTCUTS | FEAT_VIDEO_FRAMES;

    /** Decoded Go reply to ENGINE_HANDSHAKE (EXT_ENGINE_HANDSHAKE payload after the sub-kind byte). */
    static final class HandshakeReply {
        final int status;
        final int protocolVersion;
        final int minSupportedVersion;
        final int negotiatedVersion;
        final String engineId;
        final long negotiatedFeatures;
        final String reason;

        HandshakeReply(int status, int protocolVersion, int minSupportedVersion, int negotiatedVersion,
                String engineId, long negotiatedFeatures, String reason) {
            this.status = status;
            this.protocolVersion = protocolVersion;
            this.minSupportedVersion = minSupportedVersion;
            this.negotiatedVersion = negotiatedVersion;
            this.engineId = engineId;
            this.negotiatedFeatures = negotiatedFeatures;
            this.reason = reason;
        }
    }

    /** Encodes a Java-to-Go ENGINE_HANDSHAKE request payload. */
    static byte[] encodeHandshakeRequest(int version, int minVersion, String engineId, long features) {
        java.io.ByteArrayOutputStream bytes = new java.io.ByteArrayOutputStream(64);
        DataOutputStream out = new DataOutputStream(bytes);
        try {
            out.writeInt(version);
            out.writeInt(minVersion);
            writeString(out, engineId == null ? "" : engineId);
            out.writeLong(features);
        } catch (IOException impossible) {
            throw new AssertionError(impossible);
        }
        return bytes.toByteArray();
    }

    /** Decodes an EXT_ENGINE_HANDSHAKE reply payload starting at offset (1 when payload includes EXT_ENGINE_HANDSHAKE). */
    static HandshakeReply decodeHandshakeReply(byte[] payload, int offset) throws IOException {
        if (payload == null || payload.length - offset < 29) {
            throw invalidMessage("truncated engine handshake reply");
        }
        DataInputStream in = new DataInputStream(new java.io.ByteArrayInputStream(payload, offset, payload.length - offset));
        int status = in.readUnsignedByte();
        if (status != HANDSHAKE_ACCEPTED && status != HANDSHAKE_REJECTED) {
            throw invalidMessage("unknown engine handshake status " + status);
        }
        int version = in.readInt();
        int minVersion = in.readInt();
        int negotiated = in.readInt();
        String engineId = readString(in);
        long features = in.readLong();
        String reason = readString(in);
        return new HandshakeReply(status, version, minVersion, negotiated, engineId, features, reason);
    }

    /** Returns the target surface ID for a surface-scoped Go-to-Java message, or -1 for process-wide messages. */
    static int surfaceIdOfMessage(int kind, byte[] payload) {
        switch (kind) {
            case BATCH:
            case IMAGE:
            case CANVAS_IMAGE:
            case COOKIES:
            case SCAN:
                return readIntAt(payload, 0);
            case WANT_FRAME:
                return payload.length >= 4 ? readIntAt(payload, 0) : 0;
            case EXTENDED: {
                if (payload.length < 1) return -1;
                int ext = payload[0] & 0xff;
                switch (ext) {
                    case EXT_SURFACE_RESET:
                    case EXT_FRAME_RATE:
                    case EXT_GEOMETRY:
                    case EXT_KEY_REPLY:
                    case EXT_PLAY_UPDATE:
                    case EXT_DISCOVERY:
                    case EXT_GPU_FRAME:
                        return readIntAt(payload, 1);
                    default:
                        return -1;
                }
            }
            default:
                return -1;
        }
    }

    /** A zero root after the surface ID marks a batch of controls without a widget tree. */
    static boolean isControlBatch(byte[] payload) {
        return readIntAt(payload, 4) == 0;
    }

    private static int readIntAt(byte[] payload, int offset) {
        if (payload == null || payload.length < offset + 4) return -1;
        return ((payload[offset] & 0xff) << 24)
                | ((payload[offset + 1] & 0xff) << 16)
                | ((payload[offset + 2] & 0xff) << 8)
                | (payload[offset + 3] & 0xff);
    }
    /** The environment's fifth capability byte's bit for a runtime that reads EXT_NOW_PLAYING and publishes through a MediaSession (capNowPlaying in protocol.go). */
    static final int CAP_NOW_PLAYING = 4;
    /** The environment's fifth capability byte's bit for a runtime that reads EXT_AGE_SIGNALS with Play's Age Signals SDK present (capAgeSignals in protocol.go). */
    static final int CAP_AGE_SIGNALS = 8;
    /** The environment's fifth capability byte's bit for a runtime with Play Integrity on the classpath and android.play_integrity_project configured (capAttest in protocol.go). */
    static final int CAP_ATTEST = 16;
    /** The environment's fifth capability byte's bit for a runtime that reads EXT_TRIM_MEMORY (capTrimMemory in protocol.go). */
    static final int CAP_TRIM_MEMORY = 32;
    /** The environment's fifth capability byte's bit for a device with an attached, unhidden physical QWERTY keyboard (capHardwareKeyboard in protocol.go). */
    static final int CAP_HARDWARE_KEYBOARD = 64;
    /** The environment's fifth capability byte's bit for a runtime that reads EXT_AUDIO_OBSERVE and reports audio events (capAudioEvents in protocol.go). */
    static final int CAP_AUDIO_EVENTS = 128;
    /** The environment's sixth capability byte's bits for a runtime that uploads NSGC ETC2/ASTC compressed canvas textures natively on GLES 3.0 (capCompressedETC2, capCompressedASTC in protocol.go). */
    static final int CAP_COMPRESSED_ETC2 = 1;
    static final int CAP_COMPRESSED_ASTC = 2;
    /** The environment's sixth capability byte's bit for a device whose screen supports wide color gamut (capWideColor in protocol.go). */
    static final int CAP_WIDE_COLOR = 4;
    /** The environment's sixth capability byte's bit for a runtime that reads ViewProps.ScrollTarget and hands drags on Group to the target scroll view (capScrollTarget in protocol.go). */
    static final int CAP_SCROLL_TARGET = 8;
    /** The environment's sixth capability byte's bit for a runtime that reads ImageConfig.Still in bit 1 of ITEM_IMAGE's flags byte and decodes only frame 0 when set (capImageStill in protocol.go). */
    static final int CAP_IMAGE_STILL = 16;
    /** The environment's sixth capability byte's bit for a runtime that reads the trailing flags byte on ITEM_BIOMETRIC_AVAILABILITY and ITEM_BIOMETRIC_AUTHENTICATE for device-credential queries and fallback (capDeviceCredential in protocol.go). */
    static final int CAP_DEVICE_CREDENTIAL = 32;
    /** The environment's sixth capability byte's bit for a runtime that reads bit 1 of ITEM_SCREEN's second flags byte and the trailing header search configuration (capHeaderSearch in protocol.go). */
    static final int CAP_HEADER_SEARCH = 64;
    /** The environment's sixth capability byte's bit for an embedded runtime with an NsgoBillingBridge registered (capPurchases in protocol.go). */
    static final int CAP_PURCHASES = 128;
    /** The environment's seventh capability byte's bit for a runtime that writes into picked document trees: FOLDER_CREATE, FOLDER_OPEN_WRITE, FOLDER_WRITE, FOLDER_RENAME and FOLDER_DELETE, PICK_DIR_WRITE and the writable flag of a picked or reopened tree (capFolderWrite in protocol.go). */
    static final int CAP_FOLDER_WRITE = 1;
    /** The environment's seventh capability byte's bit for a runtime that reads EXT_NOTIFICATION carrying an optional encoded icon, shown with Notification.Builder.setLargeIcon, and image, shown with Notification.BigPictureStyle (capNotificationImage in protocol.go). */
    static final int CAP_NOTIFICATION_IMAGE = 2;
    /** The environment's seventh capability byte's bit for a runtime that reads ViewProps.PanScrollHandoff after ScrollTarget and shares vertical drags with an inner vertical Scroll or List back to its top before handing off to the outer pan (capPanScrollHandoff in protocol.go). */
    static final int CAP_PAN_SCROLL_HANDOFF = 4;
    /** What follows the seventh capability byte, ending the environment: no dynamic colors, Material 3's roles in light and dark (Android 14 and later), or the five tonal palettes they come from (Android 12 and 13), as DynamicColors writes them (dynamicColors* in protocol.go). */
    static final int DYNAMIC_COLORS_NONE = 0;
    static final int DYNAMIC_COLORS_ROLES = 1;
    static final int DYNAMIC_COLORS_PALETTES = 2;
    /** The environment's accessibility preferences byte, after interface orientation (a11y* in protocol.go). */
    static final int A11Y_CAPTIONS = 1;
    static final int A11Y_MONO_AUDIO = 2;
    static final int A11Y_SWITCH_CONTROL = 4;
    static final int CAP_PLAY_UPDATES = 128;
    /** The environment's third capability byte's bit for a device that plays timed vibration patterns (capHapticPatterns in protocol.go). */
    static final int CAP_HAPTIC_PATTERNS = 16;
    /** The environment's third capability byte's bit for a runtime that streams a FETCH_TO_FILE fetch to its file (Downloads.java), capFetchToFile in protocol.go: Go sends FETCH_TO_FILE only to a runtime with it. */
    static final int CAP_FETCH_TO_FILE = 64;
    /** Sets the surface's preferred frame rate: its ID and a float in Hz. */
    static final int EXT_FRAME_RATE = 1;
    /** A process-wide background download command, JSON, which NsgoEngine hands to BackgroundDownloadService. */
    static final int EXT_DOWNLOAD = 5;
    /** Submits an off-commit 3D GPU frame batch directly to a GpuView (gpu.go, GpuView). */
    static final int EXT_GPU_FRAME = 3;
    /** Enables native DevTools border-box snapshots on a surface: its ID and a flag. */
    static final int EXT_GEOMETRY = 7;
    /** Controls a pull PCM output stream and carries rendered samples (audiooutput.go, AudioOutput). */
    static final int EXT_AUDIO_OUTPUT = 6;
    /** An empty hello, or one fragment of a bulk message: its kind, total size, offset and bytes (bulk.go, BulkReader). */
    static final int EXT_BULK = 4;

    /** Reads a bundled file: its request ID and the path under assets/. */
    static final int EXT_ASSET_READ = 9;
    /** A JSON command for package gameservices to the Play Games Services hook (GameServices), answered by GAME_SERVICES_REPORT. */
    static final int EXT_GAME_SERVICES = 8;

    // Java to Go.
    static final int START = 1;
    static final int RESIZE = 2;
    static final int EVENT = 3;
    static final int ENVIRONMENT = 5;
    static final int DNS = 6;
    static final int TEST_REPLY = 9;
    static final int HOST = 10;
    /** A Choreographer frame began, answering WANT_FRAME: its frameTimeNanos as a long, then the optional surface ID. */
    static final int FRAME = 12;
    static final int FOLDER_REPLY = 13;
    static final int FETCHED = 14;
    /** What LiveUpdates reports: JSON. */
    static final int LIVE_REPORT = 15;
    /** A surface's state, end, detach or resync, after its ID (overlay.go). */
    static final int SURFACE = 16;
    /** The device's time zone: its ID, then its offset from UTC now in seconds (timezone.go). */
    static final int TIME_ZONE = 17;
    /** What RecordingService reports: JSON. */
    static final int RECORDING_REPORT = 18;
    /** Answers a SECRET: its number, an error ("" for none), whether a value was found and the value. */
    static final int SECRET_REPLY = 19;
    /** A sensor session's report or coalesced sample: JSON (sensors.go). */
    static final int SENSOR_REPORT = 20;
    /** Answers COOKIES: its surface and count, an error, "" for none, and its op, then for COOKIES_LIST the URL and the Cookie header CookieManager gave for it. */
    static final int COOKIES_SET = 21;
    /** Requests or cancels a canvas image: surface, key, generation, cancel. */
    static final int CANVAS_REQUEST = 22;
    /** What the code scanner reports: the surface, the request's count and a SCAN_FRAME with the frame's width, height and luminance, a SCAN_CLOSED, or a SCAN_FAILED with why (scan.go). */
    static final int SCAN_REPORT = 23;
    static final int DOWNLOAD_REPORT = 36;
    /** Answers EXT_AUDIO_OUTPUT, pulls the next PCM block or reports an interruption (audiooutput.go, AudioOutput). */
    static final int AUDIO_OUTPUT_REPORT = 37;

    /** Game controller connect, disconnect or button/axis state (gamepad.go, Gamepads). */
    static final int GAMEPAD = 24;

    // What a GAMEPAD message reports, as gamepad.go has them.
    static final int GAMEPAD_CONNECT = 0;
    static final int GAMEPAD_DISCONNECT = 1;
    static final int GAMEPAD_STATE = 2;

    /** Answers DISK_SPACE with its surface and count, an error ("" for none), total and allocatable bytes. */
    static final int DISK_SPACE_REPLY = 25;
    /** What a GpuView reports: surface, view ID, event kind, generation and payload (gpu.go, GpuView). */
    static final int GPU_EVENT = 34;

    /** An empty capability acknowledgement, or a bulk reply fragment. */
    static final int BULK_REPLY = 26;

    /** Answers TEXT_REQUEST with its request ID, its operation, and the reply bytes or an error. */
    static final int TEXT_REPLY = 27;
    /** Frame timestamp, display period, app UI work in nanoseconds, and whether the app changed. */
    static final int PERF_FRAME = 28;
    /** A hardware key: surface, view, scan code, Android key code, flags and name, then, for a down the view may consume, the request EXT_KEY_REPLY answers (0 or absent: none). */
    static final int PHYSICAL_KEY = 30;
    /** Reports a resolved service, its removal or an error (discovery.go). */
    static final int DISCOVERY_REPLY = 40;
    /** Answers EXT_PLAY_UPDATE: surface, request count, native UI shown, error. */
    static final int PLAY_UPDATE_REPLY = 42;
    /** Streams a bundled file: its request ID, an ASSET_* status byte and the chunk or error text. */
    static final int ASSET_REPLY = 29;
    static final int ASSET_CHUNK = 0;
    static final int ASSET_DONE = 1;
    static final int ASSET_MISSING = 2;
    static final int ASSET_FAILED = 3;
    /** What the Play Games Services hook reports: JSON (driver.ReportGameServices). */
    static final int GAME_SERVICES_REPORT = 31;

    /** A sound or player report (Audio.java, audio.go). */
    static final int AUDIO_REPORT = 33;
    /** Surface, applied commit version, and native border boxes in points. */
    static final int GEOMETRY_REPORT = 38;

    /** Answers ITEM_CAPTURE with its surface and count, an error ("" for none) and the PNG. */
    static final int CAPTURE_REPLY = 39;
    /** What CloudStorage reports for package cloud: JSON (CloudStorage). */
    static final int CLOUD_STORAGE_REPORT = 32;
    /** What DataSyncService reports for mobile.StartDataSync: JSON (DataSyncService). */
    static final int DATA_SYNC_REPORT = 43;
    /** A media command from NowPlaying's MediaSession: revision, MediaCommandKind byte and seek position in ms. */
    static final int NOW_PLAYING_COMMAND = 44;
    /** Answers EXT_AGE_SIGNALS with JSON (AgeSignals, agesignals.go). */
    static final int AGE_SIGNALS_REPLY = 45;
    /** What the Play Integrity hook reports for package attest: JSON (driver.ReportAttest). */
    static final int ATTEST_REPORT = 46;
    /** System memory pressure from ComponentCallbacks2.onTrimMemory or onLowMemory: one MemoryPressure byte. */
    static final int MEMORY_PRESSURE = 47;
    /** Startup engine protocol handshake: version, minimum supported version, engine ID and feature bitmap (handshake.go). */
    static final int ENGINE_HANDSHAKE = 48;
    /** Answers EXT_PURCHASE or delivers an unsolicited transaction update as JSON (Purchases, purchases.go). */
    static final int PURCHASE_REPLY = 49;
    /** What BackgroundRefreshService reports for core's background refresh, JSON: a run to start or stop, or a notification's answer (background.go). */
    static final int BACKGROUND_REFRESH = 50;
    /** Answers EXT_APP_SHORTCUTS with JSON (Shortcuts, shortcuts.go). */
    static final int APP_SHORTCUTS_REPLY = 51;
    /** Binary camera device list, start status, raw frame or stream end for package camera (CameraStream, camera.go). */
    static final int CAMERA_REPORT = 52;
    /** Full-duplex voice I/O reports and captured PCM frames from VoiceSession (voice_android.go). */
    static final int VOICE_REPORT = 53;
    /** Answers EXT_VIDEO_FRAME: request ID, error ("" for none), display width and height, length in milliseconds, then the frame's PNG (VideoFrame, videoframe.go). */
    static final int VIDEO_FRAME_REPLY = 54;

    // MemoryPressure levels, matching driver.MemoryPressure.
    static final int MEMORY_PRESSURE_WARNING = 1;
    static final int MEMORY_PRESSURE_CRITICAL = 2;

    /** Maps android.content.ComponentCallbacks2.TRIM_MEMORY_* levels to MEMORY_PRESSURE_* (0 when below warning). */
    static int memoryPressureOfTrim(int level) {
        switch (level) {
            case 15: // TRIM_MEMORY_RUNNING_CRITICAL
            case 80: // TRIM_MEMORY_COMPLETE
                return MEMORY_PRESSURE_CRITICAL;
            case 10: // TRIM_MEMORY_RUNNING_LOW
            case 20: // TRIM_MEMORY_UI_HIDDEN
            case 40: // TRIM_MEMORY_BACKGROUND
            case 60: // TRIM_MEMORY_MODERATE
                return MEMORY_PRESSURE_WARNING;
            default:
                return 0;
        }
    }

    // What EXT_NOW_PLAYING asks, as nowplaying.go has them.
    static final int NOW_PLAYING_CLEAR = 0;
    static final int NOW_PLAYING_PUBLISH = 1;
    static final int NOW_PLAYING_ARTWORK = 2;

    // Media command kinds, as driver.MediaCommandKind.
    static final int MEDIA_PLAY = 1;
    static final int MEDIA_PAUSE = 2;
    static final int MEDIA_TOGGLE_PLAY_PAUSE = 3;
    static final int MEDIA_STOP = 4;
    static final int MEDIA_NEXT = 5;
    static final int MEDIA_PREVIOUS = 6;
    static final int MEDIA_SEEK = 7;
    static final int MEDIA_SKIP_FORWARD = 8;
    static final int MEDIA_SKIP_BACKWARD = 9;

    // TEXT_REQUEST carries a request ID and one of these operations.
    static final int TEXT_PREPARE = 1;
    // PREPARE's base style flag for a trailing surface ID.
    static final int TEXT_PREPARE_SURFACE = 16;
    static final int TEXT_MEASURE = 2;
    static final int TEXT_LAYOUT = 3;
    static final int TEXT_LAYOUT_LINES = 4;
    static final int TEXT_CARETS = 5;
    static final int TEXT_BATCH = 6;

    /** Writes a message's part after its head. */
    interface Body {
        void write(DataOutputStream out) throws IOException;
    }

    // What an EXT_AUDIO_OUTPUT message asks and an AUDIO_OUTPUT_REPORT reports, as audiooutput.go has them.
    static final int PCM_OPEN = 1;
    static final int PCM_START = 2;
    static final int PCM_PAUSE = 3;
    static final int PCM_CLOSE = 4;
    static final int PCM_DATA = 5;
    static final int PCM_REPLY = 1;
    static final int PCM_PULL = 2;
    static final int PCM_INTERRUPTED = 3;

    // What an EXT_CAMERA message asks and a CAMERA_REPORT reports, as camera/android_wire.go has them.
    static final int CAMERA_CMD_LIST = 1;
    static final int CAMERA_CMD_START = 2;
    static final int CAMERA_CMD_STOP = 3;
    static final int CAMERA_CMD_CREDIT = 4;
    static final int CAMERA_REP_DEVICES = 1;
    static final int CAMERA_REP_STARTED = 2;
    static final int CAMERA_REP_FRAME = 3;
    static final int CAMERA_REP_ENDED = 4;

    // What a SCAN message asks and a SCAN_REPORT reports, as scan.go has them.
    static final int SCAN_START = 0;
    static final int SCAN_STOP = 1;
    static final int SCAN_FRAME = 0;
    static final int SCAN_CLOSED = 1;
    static final int SCAN_FAILED = 2;

    // What a COOKIES message asks, as driver.WebCookiesOp has them.
    static final int COOKIES_ADD = 0;
    static final int COOKIES_LIST = 1;
    static final int COOKIES_CLEAR = 2;

    // What a SECRET message asks, as secrets.go has them.
    static final int SECRET_READ = 0;
    static final int SECRET_WRITE = 1;
    static final int SECRET_DELETE = 2;

    // What a SURFACE message reports, as overlay.go has them: the window's size and place in points, then the environment, or its end, an OVERLAY_END_*.
    static final int SURFACE_STATE = 1;
    static final int SURFACE_ENDED = 2;
    static final int SURFACE_DETACH = 3;
    static final int SURFACE_RESYNC = 4;
    /** Registers or reattaches a surface with its 64-bit generation, size, folds and environment. */
    static final int SURFACE_ATTACH = 5;

    // The ITEM_WINDOW commands an overlay takes, as protocol.go's writeWindow has them.
    static final int WINDOW_NONE = 0;
    static final int WINDOW_FRAME = 1;
    static final int WINDOW_SHOW = 2;
    static final int WINDOW_HIDE = 3;
    static final int WINDOW_FRONT = 4;
    static final int WINDOW_DESTROY = 5;

    // What a FOLDER message asks, as folders.go has them.
    static final int FOLDER_LIST = 0;
    static final int FOLDER_READ = 1;
    static final int FOLDER_OPEN = 2;
    static final int FOLDER_READ_HANDLE = 3;
    static final int FOLDER_CLOSE = 4;
    static final int FOLDER_REOPEN = 5;
    static final int FOLDER_RELEASE = 6;
    static final int FOLDER_CREATE = 7;
    static final int FOLDER_OPEN_WRITE = 8;
    static final int FOLDER_WRITE = 9;
    static final int FOLDER_RENAME = 10;
    static final int FOLDER_DELETE = 11;
    /** Flag bit on ITEM_PICK_DIRECTORIES's limit word requesting a persistable read grant. */
    static final int PICK_DIR_PERSIST = 1 << 31;
    /** Flag bit on ITEM_PICK_DIRECTORIES's limit word asking for a grant that writes, persisted for writing too with PICK_DIR_PERSIST. */
    static final int PICK_DIR_WRITE = 1 << 30;

    // What a FETCH message asks and the parts of a FETCHED, as fetch.go
    // has them.
    static final int FETCH_START = 0;
    static final int FETCH_CANCEL = 1;
    static final int FETCH_TO_FILE = 2;
    static final int FETCH_NO_REDIRECT = 3;
    static final int FETCHED_PROGRESS = 0;
    static final int FETCHED_DONE = 1;

    // The parts of a HOST message, and of a HOST_CALL, as host.go has them.
    static final int HOST_EVENT = 1;
    static final int HOST_HANDLE = 2;
    static final int HOST_REPLY = 3;
    static final int HOST_TOKENS = 4;
    static final int HOST_URL_HANDLER = 5;
    static final int HOST_URL_ANSWER = 6;
    static final int CALL_CALL = 1;
    static final int CALL_OPEN_URL = 2;
    static final int CALL_ERROR = 3;

    // The parts of an image request an IMAGE message carries.
    static final int IMAGE_PLACEHOLDER = 0;
    static final int IMAGE_SOURCE = 1;

    // Authentication commands and reply phases, as driver/auth.go defines them.
    static final int AUTH_START = 0;
    static final int AUTH_OPEN = 1;
    static final int AUTH_CANCEL = 2;
    static final int AUTH_REDIRECT = 0;
    static final int AUTH_ENDED = 1;

    // Mount item kinds, as in core/mount.go.
    static final int ITEM_CREATE = 1;
    static final int ITEM_INSERT = 2;
    static final int ITEM_REMOVE = 3;
    static final int ITEM_DELETE = 4;
    static final int ITEM_FRAME = 5;
    static final int ITEM_VIEW_STYLE = 6;
    static final int ITEM_TEXT = 7;
    static final int ITEM_INPUT = 8;
    static final int ITEM_INPUT_VALUE = 9;
    static final int ITEM_EVENTS = 10;
    static final int ITEM_VIEW_PROPS = 11;
    static final int ITEM_SCROLL_CONFIG = 12;
    static final int ITEM_SCROLL_CONTENT = 13;
    static final int ITEM_FOCUS = 14;
    static final int ITEM_BLUR = 15;
    static final int ITEM_IMAGE = 16;
    static final int ITEM_MODAL = 17;
    static final int ITEM_ALERT = 18;
    static final int ITEM_DISMISS_KEYBOARD = 19;
    static final int ITEM_SCROLL_TO = 20;
    static final int ITEM_CANVAS = 21;
    static final int ITEM_SET_CLIPBOARD = 22;
    static final int ITEM_READ_CLIPBOARD = 23;
    static final int ITEM_ANNOUNCE = 24;
    static final int ITEM_KEYMAP = 26;
    static final int ITEM_STATUS_BAR = 27;
    static final int ITEM_TITLE = 28;
    static final int ITEM_BACK_UNHANDLED = 29;
    static final int ITEM_WINDOW = 30;
    static final int ITEM_MENU = 31;
    static final int ITEM_WEB = 32;
    static final int ITEM_WEB_COMMAND = 33;
    static final int ITEM_VIDEO = 34;
    static final int ITEM_VIDEO_SEEK = 35;
    static final int ITEM_NATIVE = 36;
    static final int ITEM_NATIVE_COMMAND = 37;
    static final int ITEM_ANIMATION = 38;
    static final int ITEM_ZOOM_TO = 39;
    static final int ITEM_SELECTION = 41;
    static final int ITEM_SCROLL_BY = 42;
    static final int ITEM_STICKY_CELLS = 43;
    static final int ITEM_ACCESSIBILITY_LABEL = 44;
    static final int ITEM_ACCESSIBILITY_FOCUS = 45;
    static final int ITEM_SCREEN = 46;
    static final int ITEM_OVERFLOW = 47;
    static final int ITEM_BLOCK_NATIVE = 48;
    static final int ITEM_SHADER = 49;
    static final int ITEM_SET_CLIPBOARD_IMAGE = 50;
    static final int ITEM_OPEN_URL = 51;
    static final int ITEM_PICK_IMAGES = 52;
    static final int ITEM_APPEARANCE = 53;
    static final int ITEM_POPUP_MENU = 54;
    static final int ITEM_QUIT = 55;
    static final int ITEM_BACK_PREVIEW = 56;
    static final int ITEM_HISTORY = 57;
    static final int ITEM_PICK_FILES = 58;
    static final int ITEM_SAVE_FILE = 59;
    static final int ITEM_DIRECTION = 60;
    static final int ITEM_PICK_DIRECTORIES = 62;
    static final int ITEM_OPEN_FILE = 63;
    static final int ITEM_SHARE = 64;
    static final int ITEM_INSTALL_PACKAGE = 65;
    static final int ITEM_CAN_INSTALL_PACKAGES = 66;
    static final int ITEM_INSTALL_SETTINGS = 67;
    static final int ITEM_SPEECH = 77;
    static final int ITEM_TAKE_PHOTO = 78;
    static final int ITEM_MATCH = 79;
    static final int ITEM_HAPTIC = 81;
    static final int ITEM_NOTIFICATION_PERMISSION = 82;
    static final int ITEM_SHOW_NOTIFICATION = 83;
    static final int ITEM_CLOSE_NOTIFICATION = 84;
    static final int ITEM_BADGE = 85;
    static final int ITEM_BIOMETRIC_AVAILABILITY = 86;
    static final int ITEM_BIOMETRIC_AUTHENTICATE = 87;
    static final int ITEM_OPEN_SURFACE = 68;
    static final int ITEM_OVERLAY_PERMISSION = 89;
    static final int ITEM_PERMISSION = 90;
    static final int ITEM_KEEP_AWAKE = 93;
    static final int ITEM_RELEASE_AWAKE = 94;
    static final int ITEM_AUDIO = 96;
    static final int ITEM_SHADER_TRANSITION = 75;
    static final int ITEM_SHADER_INPUT = 76;
    static final int ITEM_SPEAK = 102;
    static final int ITEM_AUTH_SESSION = 97;
    static final int ITEM_SENSOR = 103;
    static final int ITEM_ORIENTATION = 111;

    static final int ORIENTATION_PORTRAIT = 1;
    static final int ORIENTATION_PORTRAIT_UPSIDE_DOWN = 2;
    static final int ORIENTATION_LANDSCAPE_LEFT = 4;
    static final int ORIENTATION_LANDSCAPE_RIGHT = 8;
    static final int ORIENTATION_LANDSCAPE = 12;

    /**
     * Maps Android's Display.getRotation() (0/1/2/3 for 0°/90°/180°/270°) and
     * whether the current configuration is portrait to NSGo's Orientation bit
     * (matching UIKit's UIInterfaceOrientation).
     */
    static int interfaceOrientation(int rotation, boolean portrait) {
        if (portrait) {
            switch (rotation) {
                case 0: // Surface.ROTATION_0
                case 3: // Surface.ROTATION_270
                    return ORIENTATION_PORTRAIT;
                case 2: // Surface.ROTATION_180
                case 1: // Surface.ROTATION_90
                    return ORIENTATION_PORTRAIT_UPSIDE_DOWN;
                default:
                    return 0;
            }
        }
        switch (rotation) {
            case 0: // Surface.ROTATION_0
            case 1: // Surface.ROTATION_90
                return ORIENTATION_LANDSCAPE_RIGHT;
            case 2: // Surface.ROTATION_180
            case 3: // Surface.ROTATION_270
                return ORIENTATION_LANDSCAPE_LEFT;
            default:
                return 0;
        }
    }

    static final int ITEM_KEEP_IMAGE = 112;
    static final int ITEM_RELEASE_IMAGE = 113;
    static final int ITEM_REQUEST_REVIEW = 115;
    static final int ITEM_GPU = 116;
    static final int ITEM_SAVE_PREFLIGHT_ANSWER = 117;
    static final int ITEM_SAVE_FILE_PREFLIGHT = 118;
    static final int ITEM_SYSTEM_GESTURES = 121;
    static final int ITEM_HAPTIC_PATTERN = 124;
    static final int ITEM_EDIT_MENU = 126;
    static final int ITEM_CAPTURE = 132;
    static final int ITEM_SAVE_PHOTO = 136;

    // Bitmask carried in ITEM_EDIT_MENU and EVENT_EDIT_ACTION, as driver.EditAction.
    static final int EDIT_CUT = 1;
    static final int EDIT_COPY = 2;
    static final int EDIT_PASTE = 4;
    static final int EDIT_SELECT_ALL = 8;

    // What EVENT_OVERLAY_PERMISSION answers ITEM_OVERLAY_PERMISSION with, and why an overlay ends, as the driver's.
    static final int OVERLAY_DENIED = 0;
    static final int OVERLAY_GRANTED = 1;
    static final int OVERLAY_UNAVAILABLE = 2;
    static final int OVERLAY_END_DENIED = 1;
    static final int OVERLAY_END_UNAVAILABLE = 2;
    static final int OVERLAY_END_REVOKED = 3;
    static final int OVERLAY_END_REMOVED = 4;
    static final int OVERLAY_END_FAILED = 5;

    // What EVENT_NOTIFICATION answers ITEM_NOTIFICATION_PERMISSION with, as the driver's.
    static final int NOTIFICATIONS_NOT_ASKED = 0;
    static final int NOTIFICATIONS_GRANTED = 1;
    static final int NOTIFICATIONS_DENIED = 2;
    static final int NOTIFICATIONS_UNAVAILABLE = 3;

    // What EVENT_PERMISSION answers ITEM_PERMISSION with, as the driver's Permission* statuses.
    static final int PERMISSION_NOT_ASKED = 0;
    static final int PERMISSION_GRANTED = 1;
    static final int PERMISSION_DENIED = 2;
    static final int PERMISSION_UNKNOWN = 3;
    static final int PERMISSION_NOT_GATED = 4;
    static final int PERMISSION_UNAVAILABLE = 5;

    // What ITEM_PERMISSION asks, as driver.PermissionCommand.
    static final int PERMISSION_CHECK = 0;
    static final int PERMISSION_ASK = 1;
    static final int PERMISSION_OPEN_SETTINGS = 2;
    static final int PERMISSION_GUIDE = 3;
    static final int PERMISSION_STOP_GUIDE = 4;

    // View kinds, as in core/mount.go.
    static final int KIND_VIEW = 1;
    static final int KIND_TEXT = 2;
    static final int KIND_INPUT = 3;
    static final int KIND_SCROLL = 4;
    static final int KIND_IMAGE = 5;
    static final int KIND_MODAL = 6;
    static final int KIND_CANVAS = 7;
    static final int KIND_WEB = 8;
    static final int KIND_VIDEO = 9;
    static final int KIND_NATIVE = 10;
    static final int KIND_SHADER = 11;
    static final int KIND_GPU = 12;

    // View-subscribable event kinds, as in internal/driver/events.go. An event mask holds 1L << kind (1..63).
    static final int EVENT_PRESS = 1;
    static final int EVENT_PRESS_DOWN = 2;
    static final int EVENT_PRESS_UP = 3;
    static final int EVENT_LONG_PRESS = 4;
    static final int EVENT_HOVER_IN = 5;
    static final int EVENT_HOVER_OUT = 6;
    static final int EVENT_HOVER_MOVE = 7;
    static final int EVENT_FOCUS = 9;
    static final int EVENT_BLUR = 10;
    static final int EVENT_KEY_DOWN = 11;
    static final int EVENT_CHANGE_TEXT = 12;
    static final int EVENT_SUBMIT_EDITING = 13;
    static final int EVENT_SCROLL = 14;
    static final int EVENT_LOAD_START = 15;
    static final int EVENT_PROGRESS = 16;
    static final int EVENT_LOAD = 17;
    static final int EVENT_ERROR = 18;
    static final int EVENT_LOAD_END = 19;
    static final int EVENT_PRESS_OUTSIDE = 20;
    static final int EVENT_CONTEXT_MENU = 21;
    static final int EVENT_PAN = 22;
    static final int EVENT_PINCH = 23;
    static final int EVENT_ROTATION = 24;
    static final int EVENT_MESSAGE = 25;
    static final int EVENT_NAVIGATION_STATE_CHANGE = 26;
    static final int EVENT_END = 27;
    static final int EVENT_BUFFER = 28;
    /** A video paused by the system or its native controls; index is the reason. */
    static final int EVENT_VIDEO_PAUSE = 29;
    /** A video previously paused by the system or its native controls started again. */
    static final int EVENT_VIDEO_PLAY = 30;
    static final int EVENT_FILE_DRAG_ENTER = 32;
    static final int EVENT_FILE_DRAG_LEAVE = 33;
    static final int EVENT_FILE_DROP = 34;
    static final int EVENT_NATIVE = 36;
    static final int EVENT_NATIVE_SIZE = 37;
    static final int EVENT_SCROLL_DRAG_START = 38;
    static final int EVENT_SCROLL_DRAG_END = 39;
    static final int EVENT_MOMENTUM_START = 40;
    static final int EVENT_MOMENTUM_END = 41;
    static final int EVENT_SCROLL_END = 42;
    static final int EVENT_REFRESH = 43;
    static final int EVENT_SELECTION_CHANGE = 44;
    static final int EVENT_KEY_PRESS = 45;
    static final int EVENT_COMPOSITION_CHANGE = 46;
    static final int EVENT_ACCESSIBILITY_ACTION = 47;
    static final int EVENT_DOWNLOAD = 48;
    static final int EVENT_TOUCH = 49;
    static final int EVENT_CARET_MOVE = 50;
    static final int EVENT_PASTE = 51;
    static final int EVENT_WHEEL = 52;

    // Non-mask event kinds (>= 64), as in internal/driver/events.go.
    static final int EVENT_BACK = 64;
    static final int EVENT_BACK_STARTED = 65;
    static final int EVENT_BACK_CANCELLED = 66;
    static final int EVENT_ALERT = 67;
    static final int EVENT_CLIPBOARD = 68;
    static final int EVENT_KEY = 69;
    static final int EVENT_MENU = 70;
    static final int EVENT_ANIMATION = 71;
    static final int EVENT_MODAL_SHOWN = 75;
    static final int EVENT_MODAL_DISMISSED = 76;
    static final int EVENT_SCREEN_HEADER = 77;
    static final int EVENT_SCREEN_INSETS = 78;
    static final int EVENT_OPEN_URL = 79;
    static final int EVENT_PICK = 80;
    static final int EVENT_FILES = 82;
    static final int EVENT_SPEECH = 90;
    static final int EVENT_INPUT_MODALITY = 92;
    static final int EVENT_NOTIFICATION = 93;
    static final int EVENT_NOTIFICATION_PRESS = 94;
    static final int EVENT_BIOMETRIC = 95;
    static final int EVENT_OVERLAY_PERMISSION = 97;
    static final int EVENT_PERMISSION = 99;
    static final int EVENT_AUTH_SESSION = 103;
    static final int EVENT_OPEN_LINKS = 104;
    static final int EVENT_SPEAK = 107;
    static final int EVENT_SAVE_PREFLIGHT = 116;
    static final int EVENT_SHARED = 119;
    static final int EVENT_EDIT_ACTION = 123;
    static final int EVENT_SCREEN_SEARCH = 139;

    // Actions carried in EVENT_SCREEN_SEARCH's index, as driver's ScreenSearch* constants.
    static final int SCREEN_SEARCH_CHANGE = 0;
    static final int SCREEN_SEARCH_SUBMIT = 1;
    static final int SCREEN_SEARCH_CANCEL = 2;
    static final int SCREEN_SEARCH_SCOPE = 3;

    // Reasons carried in EVENT_VIDEO_PAUSE's index, as core.VideoPauseReason.
    static final int VIDEO_PAUSE_INTERRUPTION = 0;
    static final int VIDEO_PAUSE_ROUTE_LOST = 1;
    static final int VIDEO_PAUSE_CONTROLS = 2;

    static final int BIOMETRIC_NONE = 0;
    static final int BIOMETRIC_FACE = 1;
    static final int BIOMETRIC_FINGERPRINT = 2;
    static final int BIOMETRIC_SUCCESS = 1;
    static final int BIOMETRIC_FAILURE = 2;
    static final int BIOMETRIC_CANCELLED = 3;
    static final int BIOMETRIC_UNAVAILABLE = 4;
    static final int BIOMETRIC_LOCKED_OUT = 5;

    // core.Haptic, what ITEM_HAPTIC plays.
    static final int HAPTIC_SELECTION = 1;
    static final int HAPTIC_LIGHT = 2;
    static final int HAPTIC_MEDIUM = 3;
    static final int HAPTIC_HEAVY = 4;
    static final int HAPTIC_SOFT = 5;
    static final int HAPTIC_RIGID = 6;
    static final int HAPTIC_SUCCESS = 7;
    static final int HAPTIC_WARNING = 8;
    static final int HAPTIC_ERROR = 9;

    // What EVENT_INPUT_MODALITY reports, as driver's Modality constants.
    static final int MODALITY_KEYBOARD = 1;
    static final int MODALITY_POINTER = 2;

    // core.PointerEvents.
    static final int POINTER_EVENTS_NONE = 1;
    static final int POINTER_EVENTS_BOX_NONE = 2;
    static final int POINTER_EVENTS_BOX_ONLY = 3;

    // driver.MouseButton; 0 is none.
    static final int MOUSE_BUTTON_NONE = 0;
    static final int MOUSE_BUTTON_LEFT = 1;
    static final int MOUSE_BUTTON_RIGHT = 2;
    static final int MOUSE_BUTTON_MIDDLE = 3;
    static final int MOUSE_BUTTON_BACK = 4;
    static final int MOUSE_BUTTON_FORWARD = 5;

    // Web view commands, as in core/webview.go.
    static final int WEB_RELOAD = 1;
    static final int WEB_GO_BACK = 2;
    static final int WEB_GO_FORWARD = 3;
    static final int WEB_STOP_LOADING = 4;
    static final int WEB_POST_MESSAGE = 5;
    static final int WEB_INJECT_JAVASCRIPT = 6;
    // WebSendInput (7) never reaches Android, which has no trusted input.
    static final int WEB_LOAD = 8;
    /** Renders the page: the value, then the request's count and its flags (bit 0 the whole document), answered with CAPTURE_REPLY. Go sends it only to a runtime that sets CAP_WEB_SNAPSHOT. */
    static final int WEB_SNAPSHOT = 9;
    /** How a WEB_SNAPSHOT that Android cannot render answers, as driver.NoWebSnapshot, which Go reports unavailable. */
    static final String NO_WEB_SNAPSHOT = "this platform cannot render a web view's page";

    // Gesture phases, as in core/gesture.go.
    static final int GESTURE_BEGAN = 1;
    static final int GESTURE_CHANGED = 2;
    static final int GESTURE_ENDED = 3;
    static final int GESTURE_CANCELLED = 4;

    // Accessibility roles, as in core/mount.go.
    static final int ROLE_BUTTON = 1;
    static final int ROLE_LINK = 2;
    static final int ROLE_HEADER = 3;
    static final int ROLE_IMAGE = 4;
    static final int ROLE_CHECKBOX = 5;
    static final int ROLE_SWITCH = 6;
    static final int ROLE_RADIO = 7;
    static final int ROLE_TAB = 8;
    static final int ROLE_TEXT = 9;
    static final int ROLE_TEXT_FIELD = 10;
    static final int ROLE_RADIO_GROUP = 11;
    static final int ROLE_TAB_LIST = 12;
    static final int ROLE_MENU = 13;
    static final int ROLE_MENU_ITEM = 14;
    static final int ROLE_DIALOG = 15;
    static final int ROLE_ALERT = 16;
    static final int ROLE_ADJUSTABLE = 17;
    static final int ROLE_PROGRESS_BAR = 18;
    static final int ROLE_TABLE = 19;
    static final int ROLE_GRID = 20;
    static final int ROLE_ROW_GROUP = 21;
    static final int ROLE_ROW = 22;
    static final int ROLE_COLUMN_HEADER = 23;
    static final int ROLE_CELL = 24;
    static final int ROLE_LISTBOX = 25;
    static final int ROLE_OPTION = 26;
    static final int ROLE_GROUP = 27;
    static final int ROLE_REGION = 28;
    static final int ROLE_NAVIGATION = 29;
    static final int ROLE_TREE = 30;
    static final int ROLE_TREE_ITEM = 31;
    static final int ROLE_TOOLBAR = 32;
    static final int ROLE_MENU_ITEM_CHECKBOX = 33;
    static final int ROLE_MENU_ITEM_RADIO = 34;
    static final int ROLE_SPIN_BUTTON = 35;
    static final int ROLE_COMBOBOX = 36;
    static final int ROLE_STATUS = 38;
    static final int ROLE_SEARCH_FIELD = 39;
    static final int ROLE_TREE_GRID = 40;
    static final int ROLE_ROW_HEADER = 41;

    // The keys a focused view uses itself, as driver.KeyUse: a keymap binding's flags carry the ones it yields from bit 2 on.
    static final int KEY_USE_PRESS = 1;
    static final int KEY_USE_ADJUST = 2;
    static final int KEY_USE_SELECT = 4;
    static final int KEY_USE_TEXT = 8;

    // How a view is an accessibility element, as core.Accessible.
    static final int ACCESSIBLE_YES = 1;
    static final int ACCESSIBLE_NO = 2;

    // The words ITEM_DIRECTION carries, in the language the app shows, for what TalkBack has no word of its own: roles and states, by their index, as protocol.go's spoken words.
    static final int SPOKEN_LINK = 0;
    static final int SPOKEN_TAB = 1;
    static final int SPOKEN_SEARCH_BOX = 2;
    static final int SPOKEN_STATUS = 3;
    static final int SPOKEN_MENU = 4;
    static final int SPOKEN_MENU_ITEM = 5;
    static final int SPOKEN_DIALOG = 6;
    static final int SPOKEN_ALERT = 7;
    static final int SPOKEN_TABLE = 8;
    static final int SPOKEN_GRID = 9;
    static final int SPOKEN_ROW = 10;
    static final int SPOKEN_COLUMN_HEADER = 11;
    static final int SPOKEN_CELL = 12;
    static final int SPOKEN_PARTIALLY_CHECKED = 13;
    static final int SPOKEN_EXPANDED = 14;
    static final int SPOKEN_COLLAPSED = 15;
    static final int SPOKEN_SEPARATOR = 16;
    static final int SPOKEN_SPIN_BUTTON = 17;
    static final int SPOKEN_HEADING_LEVEL = 18;
    static final int SPOKEN_LEVEL = 19;
    static final int SPOKEN_LIST_BOX = 20;
    static final int SPOKEN_OPTION = 21;
    static final int SPOKEN_COMBO_BOX = 22;
    static final int SPOKEN_GROUP = 23;
    static final int SPOKEN_REGION = 24;
    static final int SPOKEN_NAVIGATION = 25;
    static final int SPOKEN_TREE = 26;
    static final int SPOKEN_TREE_ITEM = 27;
    static final int SPOKEN_TOOLBAR = 28;
    static final int SPOKEN_PRESSED = 29;
    static final int SPOKEN_BUSY = 30;
    static final int SPOKEN_TREE_GRID = 31;
    static final int SPOKEN_ROW_HEADER = 32;

    // Keyboard types, as in core/mount.go.
    static final int KEYBOARD_EMAIL = 1;
    static final int KEYBOARD_NUMBER = 2;
    static final int KEYBOARD_DECIMAL = 3;
    static final int KEYBOARD_PHONE = 4;
    static final int KEYBOARD_URL = 5;

    // Resize modes, as in core/element.go.
    static final int RESIZE_COVER = 0;
    static final int RESIZE_CONTAIN = 1;
    static final int RESIZE_STRETCH = 2;
    static final int RESIZE_CENTER = 3;
    static final int RESIZE_SCALE_DOWN = 4;

    // Modal animations, as in core/element.go.
    static final int MODAL_SLIDE = 0;
    static final int MODAL_FADE = 1;

    // Alert action roles, as in core/services.go; Default is 0.
    static final int ALERT_CANCEL = 1;
    static final int ALERT_DESTRUCTIVE = 2;

    // Transition properties, as in core/animate.go; 0 is all of them.
    static final int TRANSITION_OPACITY = 1;
    static final int TRANSITION_BACKGROUND = 2;
    static final int TRANSITION_TRANSFORM = 4;
    static final int TRANSITION_BORDER = 8;
    static final int TRANSITION_SHADOW = 16;

    // Status bar styles, as in core/statusbar.go; Auto is 1.
    static final int STATUS_BAR_DARK = 2;
    static final int STATUS_BAR_LIGHT = 3;

    // Drawing operations, as in core/canvas.go.
    static final int DRAW_SAVE = 1;
    static final int DRAW_RESTORE = 2;
    static final int DRAW_TRANSLATE = 3;
    static final int DRAW_SCALE = 4;
    static final int DRAW_ROTATE = 5;
    static final int DRAW_BEGIN_PATH = 6;
    static final int DRAW_MOVE_TO = 7;
    static final int DRAW_LINE_TO = 8;
    static final int DRAW_QUAD_TO = 9;
    static final int DRAW_CUBIC_TO = 10;
    static final int DRAW_ARC = 11;
    static final int DRAW_RECT = 12;
    static final int DRAW_ROUND_RECT = 13;
    static final int DRAW_ELLIPSE = 14;
    static final int DRAW_CLOSE_PATH = 15;
    static final int DRAW_FILL = 16;
    static final int DRAW_STROKE = 17;
    static final int DRAW_CLIP = 18;
    static final int DRAW_FILL_COLOR = 19;
    static final int DRAW_STROKE_COLOR = 20;
    static final int DRAW_LINE_WIDTH = 21;
    static final int DRAW_LINE_CAP = 22;
    static final int DRAW_LINE_JOIN = 23;
    static final int DRAW_ALPHA = 24;
    static final int DRAW_FILL_TEXT = 25;
    static final int DRAW_CLEAR = 26;
    static final int DRAW_FILL_GRADIENT = 27;
    static final int DRAW_STROKE_GRADIENT = 28;
    static final int DRAW_TRANSFORM = 29;
    static final int DRAW_SET_TRANSFORM = 30;
    static final int DRAW_COMPOSITE = 31;
    static final int DRAW_LINE_DASH = 32;
    static final int DRAW_LINE_DASH_OFFSET = 33;
    static final int DRAW_MITER_LIMIT = 34;
    static final int DRAW_SHADOW = 35;
    static final int DRAW_STROKE_TEXT = 36;
    static final int DRAW_IMAGE = 37;
    static final int DRAW_VERTICES = 40;
    static final int DRAW_ATLAS = 41;

    // Gradient spreads, as in core/canvas.go; Pad is 0.
    static final int SPREAD_REFLECT = 1;
    static final int SPREAD_REPEAT = 2;

    // Line caps and joins, as in core/canvas.go; Butt and Miter are 0.
    static final int CAP_ROUND = 1;
    static final int CAP_SQUARE = 2;
    static final int JOIN_ROUND = 1;
    static final int JOIN_BEVEL = 2;

    // Device idioms, as in core/env.go.
    static final int IDIOM_PHONE = 0;
    static final int IDIOM_TABLET = 1;
    static final int IDIOM_TV = 4;

    // driver.Selectable's off.
    static final int SELECTABLE_ON = 1;
    static final int SELECTABLE_OFF = 2;

    // Appearances, as driver.Appearance; 0 is the system's.
    static final int APPEARANCE_LIGHT = 1;
    static final int APPEARANCE_DARK = 2;

    // Text alignment, as in core/style.go.
    static final int ALIGN_CENTER = 2;
    static final int ALIGN_END = 3;
    static final int ALIGN_JUSTIFY = 4;

    // Where a line limit cuts text, as in core/text.go; 0 and Tail end
    // the last line with an ellipsis.
    static final int ELLIPSIZE_HEAD = 2;
    static final int ELLIPSIZE_MIDDLE = 3;
    static final int ELLIPSIZE_CLIP = 4;

    // Decoration styles, as in core/style.go; 0 and Solid are solid.
    static final int DECORATION_SOLID = 1;
    static final int DECORATION_DOUBLE = 2;
    static final int DECORATION_DOTTED = 3;
    static final int DECORATION_DASHED = 4;
    static final int DECORATION_WAVY = 5;

    // Border and outline styles, as in driver/effects.go; 0 is solid.
    static final int BORDER_SOLID = 0;
    static final int BORDER_DASHED = 2;
    static final int BORDER_DOTTED = 3;

    // Gradient kinds, as in driver/gradient.go.
    static final int GRADIENT_LINEAR = 0;
    static final int GRADIENT_RADIAL = 1;
    static final int GRADIENT_CONIC = 2;

    // Vertical alignments of attachments, as in core/style.go; 0 and
    // Baseline are the baseline.
    static final int VALIGN_TEXT_TOP = 2;
    static final int VALIGN_TEXT_BOTTOM = 3;
    static final int VALIGN_MIDDLE = 4;
    static final int VALIGN_CENTER = 5;

    private Protocol() {}

    static byte[] readBytes(DataInputStream in) throws IOException {
        byte[] bytes = new byte[in.readInt()];
        in.readFully(bytes);
        return bytes;
    }

    static String readString(DataInputStream in) throws IOException {
        byte[] bytes = new byte[in.readInt()];
        in.readFully(bytes);
        return new String(bytes, StandardCharsets.UTF_8);
    }

    static void writeString(DataOutputStream out, String s) throws IOException {
        byte[] bytes = s.getBytes(StandardCharsets.UTF_8);
        out.writeInt(bytes.length);
        out.write(bytes);
    }

    /** Whether bit i of a flags byte is set; Go writes the first flag lowest. */
    static boolean flag(int flags, int i) {
        return (flags & (1 << i)) != 0;
    }

    /** Encodes pasted HTML as a base64 line in EventPaste's data, as Go's readPaste reads it. */
    static void appendPasteHTML(StringBuilder data, String html) {
        if (html == null || html.isEmpty()) return;
        data.append("html\t")
                .append(java.util.Base64.getEncoder().encodeToString(html.getBytes(StandardCharsets.UTF_8)))
                .append('\n');
    }

    /** Encodes a pasted file: URI as a line in EventPaste's data. */
    static void appendPasteURI(StringBuilder data, String uri) {
        if (uri == null || uri.isEmpty()) return;
        data.append("uri\t").append(uri).append('\n');
    }

    /** Encodes a pasted file's MIME type and bytes as a line in EventPaste's data. */
    static void appendPasteFile(StringBuilder data, String mime, byte[] bytes) {
        if (mime == null || mime.isEmpty()) return;
        data.append("file\t").append(sanitizeField(mime)).append('\t')
                .append(java.util.Base64.getEncoder().encodeToString(bytes == null ? new byte[0] : bytes))
                .append('\n');
    }

    /** Replaces tab and line-break characters so an untrusted field cannot split or forge records. */
    static String sanitizeField(String s) {
        if (s == null) return "";
        return s.replace('\t', ' ').replace('\n', ' ').replace('\r', ' ');
    }

    /** Encodes a picked file as a tab-separated line in EventFiles' data, as Go's readFiles reads it. */
    static void appendPickedFile(StringBuilder data, String name, String mime, String path) {
        data.append(sanitizeField(name)).append('\t')
                .append(sanitizeField(mime)).append('\t')
                .append(sanitizeField(path)).append('\n');
    }

    /** Encodes a prepared picked image as a tab-separated line in EventPick's data, as Go's readPicked reads it. */
    static void appendPickedImage(StringBuilder data, String name, String mime, int width, int height,
            long modifiedMillis, byte[] bytes) {
        data.append(sanitizeField(name)).append('\t')
                .append(sanitizeField(mime)).append('\t')
                .append(width).append('\t').append(height).append('\t')
                .append(modifiedMillis).append('\t')
                .append(java.util.Base64.getEncoder().encodeToString(bytes == null ? new byte[0] : bytes))
                .append('\n');
    }
}
