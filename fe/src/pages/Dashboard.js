import React, { useEffect, useState } from 'react';
import api from '../api';
import TaskForm from '../components/TaskForm';
import TaskList from '../components/TaskList';
import { useNavigate } from 'react-router-dom';

export default function Dashboard() {
  const [tasks, setTasks] = useState([]);
  const [page, setPage] = useState(1);
  const [limit] = useState(10);
  const [total, setTotal] = useState(0);
  const [editingTask, setEditingTask] = useState(null);
  const [error, setError] = useState('');
  const navigate = useNavigate();

  const fetchTasks = async () => {
    try {
      const res = await api.get(`/auth/tasks?page=${page}&limit=${limit}`);
      setTasks(res.data.tasks);
      setTotal(res.data.total);
    } catch (err) {
      setError('Failed to fetch tasks');
    }
  };

  useEffect(() => {
    fetchTasks();
    // Fetch tasks on mount and when page changes
  }, [page]);

  useEffect(() => {
    // Fetch tasks immediately after login (when Dashboard mounts)
    fetchTasks();
  }, []);

  const handleLogout = async () => {
    try {
      await api.post('/logout', { refresh_token: localStorage.getItem('refresh_token') });
      localStorage.removeItem('access_token');
      localStorage.removeItem('refresh_token');
      navigate('/login');
    } catch (err) {
      setError('Logout failed');
    }
  };

  const handleCreate = async (task) => {
    try {
      await api.post('/auth/tasks', task);
      fetchTasks();
    } catch (err) {
      setError('Failed to create task');
    }
  };

  const handleEdit = async (id, updates) => {
    try {
      await api.put(`/auth/tasks/${id}`, updates);
      setEditingTask(null);
      fetchTasks();
    } catch (err) {
      setError('Failed to update task');
    }
  };

  const handleDelete = async (id) => {
    try {
      await api.delete(`/auth/tasks/${id}`);
      fetchTasks();
    } catch (err) {
      setError('Failed to delete task');
    }
  };

  return (
    <div className="min-h-screen bg-gray-100 p-4">
      <div className="flex justify-between items-center mb-4">
        <h1 className="text-2xl font-bold">Dashboard</h1>
        <button onClick={handleLogout} className="bg-red-500 text-white px-4 py-2 rounded">Logout</button>
      </div>
      {error && <div className="text-red-500 mb-2">{error}</div>}
      <TaskForm onSubmit={handleCreate} />
      <TaskList
        tasks={tasks}
        onEdit={setEditingTask}
        onDelete={handleDelete}
      />
      {editingTask && (
        <TaskForm
          initial={editingTask}
          onSubmit={task => handleEdit(editingTask.id, task)}
          onCancel={() => setEditingTask(null)}
        />
      )}
      <div className="mt-4 flex justify-center">
        <button
          className="px-3 py-1 mx-1 bg-blue-500 text-white rounded"
          disabled={page === 1}
          onClick={() => setPage(page - 1)}
        >Prev</button>
        <span className="px-3 py-1 mx-1">Page {page}</span>
        <button
          className="px-3 py-1 mx-1 bg-blue-500 text-white rounded"
          disabled={page * limit >= total}
          onClick={() => setPage(page + 1)}
        >Next</button>
      </div>
    </div>
  );
}
