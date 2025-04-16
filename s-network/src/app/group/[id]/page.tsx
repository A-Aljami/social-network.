"use client";
import React, { useState } from 'react';
import Link from 'next/link';

interface Group {
    id: string;
    name: string;
    description: string;
    memberCount: number;
}

export default function GroupPage({ params }: { params: { id: string } }) {
    const [group, setGroup] = useState<Group>({
        id: params.id,
        name: "Technology Enthusiasts",
        description: "A group for discussing latest tech trends",
        memberCount: 156
    });

    const [activeTab, setActiveTab] = useState('posts');

    const handleLeaveGroup = () => {
        // TODO: Implement leave group functionality
        console.log('Leaving group:', group.id);
    };

    const renderContent = () => {
        switch (activeTab) {
            case 'posts':
                return <div className="p-4">Group Posts Content</div>;
            case 'events':
                return <div className="p-4">Group Events Content</div>;
            case 'chat':
                return <div className="p-4">Group Chat Content</div>;
            default:
                return <div className="p-4">Group Posts Content</div>;
        }
    };

    return (
        <div className="min-h-screen bg-gray-50">
            <div className="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8 py-8">
                {/* Group Header */}
                <div className="bg-white rounded-lg shadow-sm p-6 mb-8">
                    <div className="flex justify-between items-start mb-6">
                        <Link
                            href="/group"
                            className="px-4 py-2 text-gray-600 hover:text-gray-900 flex items-center gap-2 rounded-lg hover:bg-gray-50 transition-colors duration-200"
                        >
                            <svg xmlns="http://www.w3.org/2000/svg" fill="none" viewBox="0 0 24 24" strokeWidth={2} stroke="currentColor" className="w-5 h-5">
                                <path strokeLinecap="round" strokeLinejoin="round" d="M10.5 19.5L3 12m0 0l7.5-7.5M3 12h18" />
                            </svg>
                            Back to Groups
                        </Link>
                        <button 
                            onClick={handleLeaveGroup}
                            className="px-4 py-2 text-red-600 hover:text-white hover:bg-red-600 rounded-lg border border-red-600 transition-colors duration-200"
                        >
                            Leave Group
                        </button>
                    </div>
                    <div className="flex items-center">
                        <div className="w-16 h-16 bg-indigo-100 rounded-full flex items-center justify-center text-indigo-600 font-semibold text-2xl">
                            {group.name.charAt(0)}
                        </div>
                        <div className="ml-6">
                            <h1 className="text-3xl font-bold text-gray-900">{group.name}</h1>
                            <p className="text-gray-500 mt-1">{group.memberCount} members</p>
                        </div>
                    </div>
                    <p className="text-gray-600 mt-4">{group.description}</p>
                </div>

                {/* Group Navigation Bar */}
                <div className="bg-white rounded-lg shadow-sm mb-8">
                    <nav className="flex" aria-label="Group Navigation">
                        <button
                            onClick={() => setActiveTab('posts')}
                            className={`flex-1 py-4 px-6 text-center font-medium text-sm rounded-tl-lg rounded-bl-lg transition-all duration-200 ${
                                activeTab === 'posts'
                                    ? 'bg-indigo-50 text-indigo-700 border-b-2 border-indigo-600'
                                    : 'text-gray-600 hover:bg-gray-50 hover:text-gray-900'
                            }`}
                        >
                            <span className="block">Posts</span>
                        </button>
                        <button
                            onClick={() => setActiveTab('events')}
                            className={`flex-1 py-4 px-6 text-center font-medium text-sm transition-all duration-200 ${
                                activeTab === 'events'
                                    ? 'bg-indigo-50 text-indigo-700 border-b-2 border-indigo-600'
                                    : 'text-gray-600 hover:bg-gray-50 hover:text-gray-900'
                            }`}
                        >
                            <span className="block">Events</span>
                        </button>
                        <button
                            onClick={() => setActiveTab('chat')}
                            className={`flex-1 py-4 px-6 text-center font-medium text-sm rounded-tr-lg rounded-br-lg transition-all duration-200 ${
                                activeTab === 'chat'
                                    ? 'bg-indigo-50 text-indigo-700 border-b-2 border-indigo-600'
                                    : 'text-gray-600 hover:bg-gray-50 hover:text-gray-900'
                            }`}
                        >
                            <span className="block">Group Chat</span>
                        </button>
                    </nav>
                </div>

                {/* Content Area */}
                <div className="bg-white rounded-lg shadow-sm p-6">
                    {renderContent()}
                </div>
            </div>
        </div>
    );
}