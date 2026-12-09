package dev.oneo.nsgo;

import android.graphics.Bitmap;
import android.graphics.Matrix;
import android.media.MediaMetadataRetriever;
import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.DataInputStream;
import java.io.DataOutputStream;
import java.io.IOException;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

/** Decodes a video frame for core.ExtractVideoFrame with MediaMetadataRetriever, one request at a time off the pipe's thread (EXT_VIDEO_FRAME, VIDEO_FRAME_REPLY). */
final class VideoFrame {
    private VideoFrame() {}

    interface Reporter {
        void report(byte[] reply);
    }

    private static final ExecutorService DECODER = Executors.newSingleThreadExecutor(r -> {
        Thread t = new Thread(r, "nsgo-video-frame");
        t.setDaemon(true);
        return t;
    });

    /** Reads request, its ID, position in milliseconds, maximum edge and path, and answers it on the decoder's thread. */
    static void handle(byte[] request, Reporter reporter) {
        DECODER.execute(() -> {
            int id = 0;
            try {
                DataInputStream in = new DataInputStream(new ByteArrayInputStream(request));
                id = in.readInt();
                long atMs = Math.max(0L, in.readLong());
                int maxEdge = Math.max(0, in.readInt());
                String path = Protocol.readString(in);
                reporter.report(decode(id, path, atMs, maxEdge));
            } catch (IOException | RuntimeException failure) {
                String message = failure.getMessage();
                reporter.report(reply(id, message == null || message.isEmpty() ? failure.toString() : message, 0, 0, 0, null));
            }
        });
    }

    private static byte[] decode(int id, String path, long atMs, int maxEdge) throws IOException {
        MediaMetadataRetriever retriever = new MediaMetadataRetriever();
        try {
            retriever.setDataSource(path);
            long durationMs = number(retriever.extractMetadata(MediaMetadataRetriever.METADATA_KEY_DURATION));
            int width = (int) number(retriever.extractMetadata(MediaMetadataRetriever.METADATA_KEY_VIDEO_WIDTH));
            int height = (int) number(retriever.extractMetadata(MediaMetadataRetriever.METADATA_KEY_VIDEO_HEIGHT));
            int rotation = (int) number(retriever.extractMetadata(MediaMetadataRetriever.METADATA_KEY_VIDEO_ROTATION));
            if (durationMs > 0) atMs = Math.min(atMs, durationMs - 1);
            // The first frame is the nearest sync frame; a position asks for the exact one, which decodes from the sync frame before it.
            Bitmap frame = retriever.getFrameAtTime(atMs * 1000,
                    atMs > 0 ? MediaMetadataRetriever.OPTION_CLOSEST : MediaMetadataRetriever.OPTION_CLOSEST_SYNC);
            if (frame == null) return reply(id, "no video", 0, 0, 0, null);
            boolean turned = rotation == 90 || rotation == 270;
            // Recent retrievers return the frame upright; an older one returns the coded picture, whose shape is the coded size's. A half turn keeps the shape, so it is left to the retriever.
            boolean coded = width != height && (frame.getWidth() > frame.getHeight()) == (width > height);
            if (turned && coded) {
                Matrix turn = new Matrix();
                turn.postRotate(rotation);
                Bitmap upright = Bitmap.createBitmap(frame, 0, 0, frame.getWidth(), frame.getHeight(), turn, true);
                frame.recycle();
                frame = upright;
            }
            if (turned) {
                int w = width;
                width = height;
                height = w;
            }
            if (width <= 0 || height <= 0) {
                width = frame.getWidth();
                height = frame.getHeight();
            }
            int longer = Math.max(frame.getWidth(), frame.getHeight());
            if (maxEdge > 0 && longer > maxEdge) {
                double scale = (double) maxEdge / longer;
                Bitmap small = Bitmap.createScaledBitmap(frame,
                        Math.max(1, (int) Math.round(frame.getWidth() * scale)),
                        Math.max(1, (int) Math.round(frame.getHeight() * scale)), true);
                frame.recycle();
                frame = small;
            }
            ByteArrayOutputStream png = new ByteArrayOutputStream();
            boolean encoded = frame.compress(Bitmap.CompressFormat.PNG, 100, png);
            frame.recycle();
            if (!encoded) return reply(id, "the frame cannot be encoded", 0, 0, 0, null);
            return reply(id, "", width, height, durationMs, png.toByteArray());
        } finally {
            retriever.release();
        }
    }

    private static long number(String value) {
        if (value == null || value.isEmpty()) return 0;
        try {
            return Long.parseLong(value);
        } catch (NumberFormatException e) {
            return 0;
        }
    }

    /** VIDEO_FRAME_REPLY's payload: ID, error, display size, length in milliseconds and the PNG, if any. */
    private static byte[] reply(int id, String error, int width, int height, long durationMs, byte[] png) {
        ByteArrayOutputStream bytes = new ByteArrayOutputStream();
        DataOutputStream out = new DataOutputStream(bytes);
        try {
            out.writeInt(id);
            Protocol.writeString(out, error);
            out.writeInt(width);
            out.writeInt(height);
            out.writeLong(durationMs);
            if (png != null) out.write(png);
        } catch (IOException impossible) {
            throw new AssertionError(impossible);
        }
        return bytes.toByteArray();
    }
}
