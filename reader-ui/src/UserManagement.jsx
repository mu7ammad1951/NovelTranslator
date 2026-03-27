import React, { useCallback, useContext, useEffect, useState } from 'react';
import { adminFetch } from './adminApi';
import { AuthContext } from './context/auth-context';

const UserManagement = () => {
  const { user } = useContext(AuthContext);
  const isAdmin = user?.role === 'admin';
  const [users, setUsers] = useState([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState(null);
  const [savingUserId, setSavingUserId] = useState(null);
  const [statusMessage, setStatusMessage] = useState('');

  const fetchUsers = useCallback(async () => {
    if (!isAdmin) {
      return;
    }
    try {
      setLoading(true);
      setError(null);
      const res = await adminFetch('/api/admin/users');
      if (!res.ok) throw new Error('Failed to fetch users');
      const data = await res.json();
      setUsers(data);
    } catch (err) {
      setError(err.message);
    } finally {
      setLoading(false);
    }
  }, [isAdmin]);


  useEffect(() => {
    fetchUsers();
  }, [fetchUsers]);

  const handleRoleChange = async (id, newRole) => {
    setStatusMessage('');
    setError(null);
    setSavingUserId(id);
    try {
      const res = await adminFetch(`/api/admin/users/${id}/role`, {
        method: 'PATCH',
        body: JSON.stringify({ role: newRole }),
      });
      if (!res.ok) throw new Error('Failed to update role');
      await fetchUsers();
      setStatusMessage('User role updated successfully.');
    } catch (err) {
      setError(err.message);
    } finally {
      setSavingUserId(null);
    }
  };

  if (!isAdmin) {
    return (
      <div className="text-sm text-stone-500 dark:text-stone-400">
        User management is available to admins only.
      </div>
    );
  }

  if (loading) {
    return <div className="text-sm text-stone-500">Loading users...</div>;
  }

  return (
    <div>
      <h2 className="text-xl font-bold mb-4">Manage Users</h2>
      {error && <div className="text-red-600 mb-4">{error}</div>}
      {statusMessage && <div className="text-green-600 mb-4">{statusMessage}</div>}
      <table className="w-full text-left border-collapse">
        <thead>
          <tr className="border-b dark:border-stone-700">
            <th className="py-2">ID</th>
            <th className="py-2">Username</th>
            <th className="py-2">Role</th>
            <th className="py-2">Created At</th>
          </tr>
        </thead>
        <tbody>
          {users.map((user) => (
            <tr key={user.id} className="border-b dark:border-stone-800">
              <td className="py-2">{user.id}</td>
              <td className="py-2">{user.username}</td>
              <td className="py-2">
                <select
                  value={user.role}
                  onChange={(e) => handleRoleChange(user.id, e.target.value)}
                  disabled={savingUserId === user.id}
                  className="bg-white dark:bg-stone-700 border border-stone-300 dark:border-stone-600 rounded p-1"
                >
                  <option value="reader">reader</option>
                  <option value="editor">editor</option>
                  <option value="admin">admin</option>
                </select>
                {savingUserId === user.id && (
                  <span className="ml-2 text-xs text-stone-500">Saving...</span>
                )}
              </td>
              <td className="py-2">{new Date(user.created_at).toLocaleString()}</td>
            </tr>
          ))}
          {users.length === 0 && (
            <tr>
              <td colSpan="4" className="py-4 text-center text-stone-500">
                No users found.
              </td>
            </tr>
          )}
        </tbody>
      </table>
    </div>
  );
};

export default UserManagement;
