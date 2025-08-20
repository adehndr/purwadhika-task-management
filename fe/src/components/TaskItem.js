import React from 'react';

export default function TaskItem({ task, onEdit, onDelete }) {
  return (
    <li className="flex justify-between items-center border-b py-2">
      <div>
        <div className="font-semibold">{task.title}</div>
        <div className="text-gray-600 text-sm">{task.description}</div>
        <div className="text-xs text-gray-400">Status: {task.status}</div>
        <div className="text-xs text-gray-400">Created By: {task.created_by}</div>
      </div>
      <div className="flex gap-2">
        <button
          className="bg-yellow-500 text-white px-2 py-1 rounded"
          onClick={() => onEdit(task)}
        >Edit</button>
        <button
          className="bg-red-500 text-white px-2 py-1 rounded"
          onClick={() => onDelete(task.id)}
        >Delete</button>
      </div>
    </li>
  );
}
