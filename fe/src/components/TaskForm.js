import React, { useState } from 'react';

export default function TaskForm({ initial, onSubmit, onCancel }) {
  const [title, setTitle] = useState(initial?.title || '');
  const [description, setDescription] = useState(initial?.description || '');
  const [status, setStatus] = useState(initial?.status || 'pending');
  const [createdBy, setCreatedBy] = useState(initial?.created_by || '');

  const handleSubmit = (e) => {
    e.preventDefault();
    if (!createdBy) {
      alert("Created By (email) is required");
      return;
    }
    onSubmit({ title, description, status, created_by: createdBy, email: createdBy });
  };

  return (
    <form className="bg-white p-4 rounded shadow mb-4" onSubmit={handleSubmit}>
      <div className="mb-2">
        <input
          type="text"
          placeholder="Title"
          className="w-full p-2 border rounded"
          value={title}
          onChange={e => setTitle(e.target.value)}
          required
        />
      </div>
      <div className="mb-2">
        <textarea
          placeholder="Description"
          className="w-full p-2 border rounded"
          value={description}
          onChange={e => setDescription(e.target.value)}
        />
      </div>
      <div className="mb-2">
        <input
          type="text"
          placeholder="Created By (email)"
          className="w-full p-2 border rounded"
          value={createdBy}
          onChange={e => setCreatedBy(e.target.value)}
          required
        />
      </div>
      <div className="mb-2">
        <select
          className="w-full p-2 border rounded"
          value={status}
          onChange={e => setStatus(e.target.value)}
        >
          <option value="pending">Pending</option>
          <option value="in_progress">In Progress</option>
          <option value="done">Done</option>
        </select>
      </div>
      <div className="flex gap-2">
        <button className="bg-green-500 text-white px-4 py-2 rounded" type="submit">
          {initial ? 'Update Task' : 'Create Task'}
        </button>
        {onCancel && (
          <button className="bg-gray-400 text-white px-4 py-2 rounded" type="button" onClick={onCancel}>
            Cancel
          </button>
        )}
      </div>
    </form>
  );
}
