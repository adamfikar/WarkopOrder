import { useEffect, useRef, useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';

export type RealtimeStatus = 'LIVE' | 'RECONNECTING' | 'POLLING';

interface UseRealtimeSyncOptions {
  enabled: boolean;
  soundEnabled?: boolean;
}

let sharedAudioCtx: AudioContext | null = null;

function getAudioContext(): AudioContext | null {
  try {
    const AudioCtx =
      window.AudioContext ||
      (window as unknown as { webkitAudioContext: typeof AudioContext }).webkitAudioContext;
    if (!AudioCtx) return null;
    if (!sharedAudioCtx) {
      sharedAudioCtx = new AudioCtx();
    }
    if (sharedAudioCtx.state === 'suspended') {
      void sharedAudioCtx.resume();
    }
    return sharedAudioCtx;
  } catch {
    return null;
  }
}

// Unlock Web Audio on first user interaction so Chrome/Edge autoplay policy allows SSE chimes
export function unlockNotificationAudio() {
  getAudioContext();
}

export function playOrderChime() {
  try {
    const ctx = getAudioContext();
    if (!ctx) return;

    const now = ctx.currentTime;
    const notes = [
      { freq: 880, start: 0, dur: 0.16 },
      { freq: 1174.66, start: 0.14, dur: 0.28 },
    ];

    for (const n of notes) {
      const osc = ctx.createOscillator();
      const gain = ctx.createGain();
      osc.type = 'triangle';
      osc.frequency.setValueAtTime(n.freq, now + n.start);
      gain.gain.setValueAtTime(0.001, now + n.start);
      gain.gain.linearRampToValueAtTime(0.32, now + n.start + 0.02);
      gain.gain.exponentialRampToValueAtTime(0.001, now + n.start + n.dur);
      osc.connect(gain);
      gain.connect(ctx.destination);
      osc.start(now + n.start);
      osc.stop(now + n.start + n.dur + 0.02);
    }
  } catch {
    // Ignore autoplay restriction silently; visual indicators remain primary
  }
}

export function useRealtimeSync({ enabled, soundEnabled = false }: UseRealtimeSyncOptions): RealtimeStatus {
  const queryClient = useQueryClient();
  const [status, setStatus] = useState<RealtimeStatus>('RECONNECTING');
  const soundRef = useRef(soundEnabled);
  soundRef.current = soundEnabled;

  // Unlock AudioContext on first click/touch/keypress on the page
  useEffect(() => {
    const unlock = () => unlockNotificationAudio();
    window.addEventListener('pointerdown', unlock, { passive: true });
    window.addEventListener('keydown', unlock, { passive: true });
    return () => {
      window.removeEventListener('pointerdown', unlock);
      window.removeEventListener('keydown', unlock);
    };
  }, []);

  useEffect(() => {
    if (!enabled) return;

    const apiBase = import.meta.env.VITE_API_BASE_URL ?? '';
    const es = new EventSource(`${apiBase}/api/v1/events/stream`, { withCredentials: true });

    const onConnected = () => setStatus('LIVE');
    const onUpdate = (ev: MessageEvent) => {
      setStatus('LIVE');
      try {
        const parsed = JSON.parse(ev.data) as { type?: string };
        if (
          (parsed.type === 'order.created' || parsed.type === 'payment.confirmed') &&
          soundRef.current
        ) {
          playOrderChime();
        }
      } catch {
        // Ignore malformed event
      }
      queryClient.invalidateQueries({ queryKey: ['staff-orders'] });
      queryClient.invalidateQueries({ queryKey: ['staff-tables'] });
      queryClient.invalidateQueries({ queryKey: ['kitchen-queue'] });
    };

    es.addEventListener('connected', onConnected);
    es.addEventListener('update', onUpdate);
    es.onopen = () => setStatus('LIVE');
    es.onerror = () => {
      setStatus(navigator.onLine ? 'POLLING' : 'RECONNECTING');
    };

    return () => {
      es.removeEventListener('connected', onConnected);
      es.removeEventListener('update', onUpdate);
      es.close();
    };
  }, [enabled, queryClient]);

  return status;
}
