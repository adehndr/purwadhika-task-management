import React from 'react';
import TaskItem from './TaskItem';

export default function TaskList({ tasks, onEdit, onDelete }) {
  return (
    <div className="bg-white rounded shadow p-4 mb-4">
      <h2 className="text-xl font-bold mb-2">Tasks</h2>
      {tasks.length === 0 ? (
        <div className="text-gray-500">No tasks found.</div>
      ) : (
        <ul>
          {tasks.map(task => (
            <TaskItem key={task.id} task={task} onEdit={onEdit} onDelete={onDelete} />
          ))}
        </ul>
      )}
    </div>
  );
}
