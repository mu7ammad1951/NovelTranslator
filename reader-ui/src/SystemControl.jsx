import React, { useCallback, useEffect, useState } from 'react';
import { adminFetch } from './adminApi';

export default function SystemControl() {
  const [paused, setPaused] = useState(false);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState(null);

  const fetchStatus = useCallback(async (showLoading = true) => {
    try {
      if (showLoading) setLoading(true);
      setError(null);
      const res = await adminFetch('/api/admin/system/status');
      if (!res.ok) throw new Error('Failed to fetch system status');
      const data = await res.json();
      setPaused(data.paused);
    } catch (err) {
      setError(err.message);
    } finally {
      if (showLoading) setLoading(false);
    }
  }, []);

  useEffect(() => {
    fetchStatus();
    // Poll the status every 5 seconds to react to backend changes dynamically
    const intervalId = setInterval(() => {
      fetchStatus(false); // background poll
    }, 5000);
    return () => clearInterval(intervalId);
  }, [fetchStatus]);

  const toggleStatus = async () => {
    const endpoint = paused ? '/api/admin/system/resume' : '/api/admin/system/pause';
    try {
      setLoading(true);
      setError(null);
      const res = await adminFetch(endpoint, { method: 'POST' });
      if (!res.ok) throw new Error(`Failed to ${paused ? 'resume' : 'pause'} system`);
      const data = await res.json();
      setPaused(data.paused);
    } catch (err) {
      setError(err.message);
    } finally {
      setLoading(false);
    }
  };

  if (loading && error === null) {
    return <div className="text-sm text-stone-500">Loading state...</div>;
  }

  return (
    <div className="flex items-center gap-3 bg-white dark:bg-stone-800 border border-stone-200 dark:border-stone-700 px-3 py-1.5 rounded-full shadow-sm">
      <div className="flex items-center gap-2">
        {/* Status Indicator Dot */}
        <span className="relative flex h-3 w-3">
          {paused ? (
            <span className="relative inline-flex rounded-full h-3 w-3 bg-amber-500"></span>
          ) : (
            <>
              <span className="animate-ping absolute inline-flex h-full w-full rounded-full bg-green-400 opacity-75"></span>
              <span className="relative inline-flex rounded-full h-3 w-3 bg-green-500"></span>
            </>
          )}
        </span>
        <span className="text-sm font-medium text-stone-700 dark:text-stone-300">
          {paused ? 'Translators Paused' : 'Translators Active'}
        </span>
      </div>
      
      {error && <span className="text-xs text-red-500" title={error}>Error</span>}
      
      <button
        onClick={toggleStatus}
        disabled={loading}
        className={`ml-2 text-xs px-2.5 py-1 rounded font-medium transition-colors border
          ${paused 
            ? 'bg-green-50 text-green-700 border-green-200 hover:bg-green-100 dark:bg-green-900/30 dark:text-green-400 dark:border-green-800 dark:hover:bg-green-900/50' 
            : 'bg-amber-50 text-amber-700 border-amber-200 hover:bg-amber-100 dark:bg-amber-900/30 dark:text-amber-400 dark:border-amber-800 dark:hover:bg-amber-900/50'
          } disabled:opacity-50 disabled:cursor-not-allowed cursor-pointer`}
      >
        {loading ? '...' : (paused ? 'Resume' : 'Pause')}
      </button>
    </div>
  );
}
