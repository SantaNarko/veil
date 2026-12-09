package com.santanarko.veil;

import android.animation.ValueAnimator;
import android.content.Context;
import android.graphics.*;
import android.view.View;

public class PowerButton extends View {
    private final Paint ring = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Paint fill = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Paint glow = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Paint icon = new Paint(Paint.ANTI_ALIAS_FLAG);
    private int color = 0xFF8B93AD;
    private String state = "off";
    private float pulse = 1f;
    private final ValueAnimator anim;

    public PowerButton(Context c) {
        super(c);
        ring.setStyle(Paint.Style.STROKE);
        icon.setStyle(Paint.Style.STROKE);
        icon.setStrokeCap(Paint.Cap.ROUND);
        anim = ValueAnimator.ofFloat(0.35f, 1f);
        anim.setDuration(900);
        anim.setRepeatMode(ValueAnimator.REVERSE);
        anim.setRepeatCount(ValueAnimator.INFINITE);
        anim.addUpdateListener(a -> { pulse = (float) a.getAnimatedValue(); invalidate(); });
        setLayerType(LAYER_TYPE_SOFTWARE, null);
    }

    public void setState(String s) {
        state = s;
        color = s.equals("on") ? 0xFF2FE39A : s.equals("connecting") ? 0xFFFFB547 : 0xFF8B93AD;
        if (s.equals("connecting")) { if (!anim.isRunning()) anim.start(); } else { anim.cancel(); pulse = 1f; }
        invalidate();
    }

    @Override protected void onDraw(Canvas c) {
        float w = getWidth(), h = getHeight(), cx = w / 2, cy = h / 2;
        float r = Math.min(w, h) * 0.36f;
        float d = getResources().getDisplayMetrics().density;
        // glow
        int glowAlpha = state.equals("off") ? 40 : (int) (90 * pulse);
        glow.setShader(new RadialGradient(cx, cy, r * 1.45f, (color & 0x00FFFFFF) | (glowAlpha << 24), 0x00000000, Shader.TileMode.CLAMP));
        c.drawCircle(cx, cy, r * 1.45f, glow);
        // body
        fill.setShader(new RadialGradient(cx, cy - r * 0.3f, r * 1.2f, 0xFF232A44, 0xFF121625, Shader.TileMode.CLAMP));
        c.drawCircle(cx, cy, r, fill);
        ring.setStrokeWidth(2.5f * d);
        ring.setColor(state.equals("off") ? 0xFF262C42 : color);
        c.drawCircle(cx, cy, r, ring);
        // power icon
        icon.setColor(color);
        icon.setStrokeWidth(5.5f * d);
        float ir = r * 0.38f;
        RectF oval = new RectF(cx - ir, cy - ir + ir * 0.12f, cx + ir, cy + ir + ir * 0.12f);
        c.drawArc(oval, -60, 300, false, icon);
        c.drawLine(cx, cy - ir * 1.15f, cx, cy - ir * 0.05f, icon);
    }
}
