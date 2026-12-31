// A login in the browser (the OAuth device flow, routes 62 and 63), for
// the Tokens table, the header's pill and the Sync page's box: the code
// shown, GitHub's answer polled each second. The token never reaches the
// page.
import { onBeforeUnmount, ref } from 'vue';
import { getDeviceLogin, message, startDeviceLogin, type DeviceLogin } from '@/api';

export function useDeviceLogin(onDone: () => void | Promise<void>) {
  const dev = ref<DeviceLogin | null>(null);
  const copied = ref(false);
  let poll: ReturnType<typeof setInterval> | undefined;
  // start answers why the login did not start, '' when it did
  async function start(forge: string | (() => Promise<DeviceLogin>), packages = false): Promise<string> {
    copied.value = false;
    try {
      dev.value = await (typeof forge === 'string' ? startDeviceLogin(forge, packages) : forge());
    } catch (e) {
      return message(e);
    }
    if (dev.value.verification_uri) window.open(dev.value.verification_uri, '_blank', 'noopener');
    clearInterval(poll);
    poll = setInterval(async () => {
      const d = await getDeviceLogin().catch(() => null);
      if (!d || d.user_code !== dev.value?.user_code) return;
      dev.value = d;
      if (d.state === 'waiting') return;
      clearInterval(poll);
      if (d.state === 'done') await onDone();
    }, 1000);
    return '';
  }
  async function copyCode() {
    try {
      await navigator.clipboard.writeText(dev.value?.user_code ?? '');
      copied.value = true;
    } catch {
      // no clipboard: the code is on the page
    }
  }
  onBeforeUnmount(() => clearInterval(poll));
  return { dev, copied, start, copyCode };
}
