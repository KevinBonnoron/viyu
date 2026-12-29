import { useEffect, useState } from 'react';
import { type LoginMethods, loginMethods } from '@/lib/login-methods';
import { pb } from '@/lib/pocketbase';

export function useLoginMethods() {
  const [methods, setMethods] = useState<LoginMethods | null>();
  useEffect(() => {
    const controller = new AbortController();
    void pb
      .collection('users')
      .listAuthMethods({ requestKey: null, signal: controller.signal, cache: 'no-store' })
      .then((result) => setMethods(loginMethods(result)))
      .catch(() => {
        if (!controller.signal.aborted) {
          setMethods(null);
        }
      });
    return () => controller.abort();
  }, []);
  return methods;
}
