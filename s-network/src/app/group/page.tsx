"use client";
import React, { useState, useEffect, useRef, useCallback } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { Loader2, Bell } from "../components/icons";

interface Group {
    id: number;
    title: string;
    description: string;
    member_count: number;
    creator_id: number;
    created_at: string;
}

export default function Groups() {
    const router = useRouter();
    const [groups, setGroups] = useState<Group[]>([]);
    const [isLoading, setIsLoading] = useState(true);
    const [error, setError] = useState<string | null>(null);
    const [showCreateModal, setShowCreateModal] = useState(false);
    const [newGroup, setNewGroup] = useState({
        title: "",
        description: ""
    });
    const [hasNewGroups, setHasNewGroups] = useState(false);
    const [recentGroup, setRecentGroup] = useState<Group | null>(null);
    
    // WebSocket reference
    const wsRef = useRef<WebSocket | null>(null);
    const [wsConnected, setWsConnected] = useState(false);
    const reconnectTimeoutRef = useRef<NodeJS.Timeout | null>(null);
    const lastFetchTimeRef = useRef<number>(0);
    const wsRetryCountRef = useRef<number>(0);
    const maxWsRetries = 3;

    // Fetch groups from the API
    const fetchGroups = useCallback(async (isAutoRefresh = false) => {
        // Prevent multiple fetches within a short time period
        const now = Date.now();
        if (isAutoRefresh && now - lastFetchTimeRef.current < 2000) {
            console.log('Skipping group fetch - too soon since last fetch');
            return;
        }
        
        lastFetchTimeRef.current = now;
        
        try {
            // Only show loading indicator for initial load, not for refreshes
            if (groups.length === 0 && !isAutoRefresh) {
                setIsLoading(true);
            }
            
            const backendUrl = process.env.NEXT_PUBLIC_BACKEND_URL || "http://localhost:8080";
            const response = await fetch(`${backendUrl}/api/group`, {
                credentials: "include",
            });
            
            if (!response.ok) {
                throw new Error(`HTTP error! Status: ${response.status}`);
            }
            
            const data = await response.json();
            const newData = Array.isArray(data) ? data : [];
            
            if (groups.length > 0) {
                // Check if we have new groups
                const newGroups = newData.filter(
                    newGroup => !groups.some(existingGroup => existingGroup.id === newGroup.id)
                );
                
                if (newGroups.length > 0) {
                    console.log(`Found ${newGroups.length} new groups`);
                    setGroups(newData);
                    setHasNewGroups(false);
                    
                    // Show the most recent new group
                    setRecentGroup(newGroups[0]);
                    setTimeout(() => setRecentGroup(null), 3000);
                } else if (JSON.stringify(groups) !== JSON.stringify(newData)) {
                    // If groups have been updated but no new ones added
                    setGroups(newData);
                }
            } else {
                // Initial load
                setGroups(newData);
            }
            
            setIsLoading(false);
        } catch (err) {
            console.error("Failed to fetch groups:", err);
            if (!isAutoRefresh) {
                setError("Failed to load groups. Please try again later.");
            }
            setIsLoading(false);
        }
    }, [groups]);

    // Setup real-time updates
    useEffect(() => {
        // Set up WebSocket connection
        const setupWebSocket = () => {
            // Don't attempt WebSocket if we've exceeded retry limit
            if (wsRetryCountRef.current >= maxWsRetries) {
                console.log('Max WebSocket retry attempts reached. Falling back to polling only.');
                return;
            }
           
            try {
                const backendUrl = process.env.NEXT_PUBLIC_BACKEND_URL || "http://localhost:8080";
                // Properly construct WebSocket URL
                const wsUrl = backendUrl.replace(/^https?/, 'ws');
                // console.log('Attempting WebSocket connection to:', `${wsUrl}/api/group/ws`);
                const socket = new WebSocket(`${wsUrl}/api/group/ws`);
                
                socket.onopen = () => {
                    // console.log(`WebSocket connection established for groups at ${wsUrl}/api/group/ws`);
                    setWsConnected(true);
                    wsRetryCountRef.current = 0; // Reset retry count on successful connection
                    
                    // If we had a reconnect timeout, clear it
                    if (reconnectTimeoutRef.current) {
                        clearTimeout(reconnectTimeoutRef.current);
                        reconnectTimeoutRef.current = null;
                    }
                };
                
                socket.onmessage = (event) => {
                    try {
                        const data = JSON.parse(event.data);
                        console.log('WebSocket message received:', data);
                        
                        if (data.type === 'new_group') {
                            // A new group was created
                            setHasNewGroups(true);
                            
                            // If the message includes the group data, we can add it directly
                            if (data.group) {
                                setGroups(prevGroups => [data.group, ...prevGroups]);
                                setRecentGroup(data.group);
                                setTimeout(() => setRecentGroup(null), 3000);
                            } else {
                                // Otherwise, we'll need to refresh to get the new group
                                fetchGroups();
                            }
                        } else if (data.type === 'ping') {
                            // Respond with pong to keep connection alive
                            socket.send(JSON.stringify({ type: 'pong' }));
                        }
                    } catch (error) {
                        console.error('Error parsing WebSocket message:', error);
                    }
                };
                
                socket.onclose = (event) => {
                    console.log('WebSocket connection closed', event.code, event.reason);
                    setWsConnected(false);
                    
                    // Attempt to reconnect with exponential backoff
                    if (!event.wasClean && wsRetryCountRef.current < maxWsRetries) {
                        wsRetryCountRef.current += 1;
                        const reconnectDelay = Math.min(30000, 1000 * Math.pow(2, wsRetryCountRef.current));
                        console.log(`Attempting to reconnect (${wsRetryCountRef.current}/${maxWsRetries}) in ${reconnectDelay/1000} seconds`);
                        
                        reconnectTimeoutRef.current = setTimeout(() => {
                            if (wsRef.current?.readyState !== WebSocket.OPEN) {
                                setupWebSocket();
                            }
                        }, reconnectDelay);
                    } else if (wsRetryCountRef.current >= maxWsRetries) {
                        console.log('Max WebSocket reconnection attempts reached. Real-time updates disabled.');
                    }
                };
                
                socket.onerror = (event) => {
                    // Try to extract more info from the event
                    let errorMsg = 'WebSocket error';
                    if (event && 'message' in event) errorMsg += `: ${event.message}`;
                    if (event && 'type' in event) errorMsg += ` (type: ${event.type})`;
                    console.log(errorMsg, event);
                    wsRetryCountRef.current += 1;
                };
                
                wsRef.current = socket;
            } catch (error) {
                console.error('Failed to setup WebSocket:', error);
            }
        };
        
        // Initial fetch and WebSocket setup
        fetchGroups();
        // setupWebSocket();
        
        // Cleanup on unmount
        return () => {
            if (wsRef.current?.readyState === WebSocket.OPEN) {
                wsRef.current.close();
            }
            
            if (reconnectTimeoutRef.current) {
                clearTimeout(reconnectTimeoutRef.current);
            }
        };
    }, [fetchGroups]);
    
    // Poll for new groups every 5 seconds
    useEffect(() => {
        const groupCheckInterval = setInterval(() => {
            console.log("Auto-checking for new groups");
            fetchGroups(true);
        }, 5000); // Check every 5 seconds
        
        return () => {
            clearInterval(groupCheckInterval);
        };
    }, [fetchGroups]);

    const handleCreateGroup = async (e: React.FormEvent) => {
        e.preventDefault();
        
        if (!newGroup.title.trim()) {
            setError("Group title is required");
            return;
        }
        
        try {
            setIsLoading(true);
            const backendUrl = process.env.NEXT_PUBLIC_BACKEND_URL || "http://localhost:8080";
            const response = await fetch(`${backendUrl}/api/group`, {
                method: "POST",
                headers: {
                    "Content-Type": "application/json",
                },
                credentials: "include",
                body: JSON.stringify(newGroup),
            });
            
            if (!response.ok) {
                throw new Error(`HTTP error! Status: ${response.status}`);
            }
            
            const createdGroup = await response.json();
            
            // Add the new group to the list
            setGroups(prev => [createdGroup, ...prev]);
            setRecentGroup(createdGroup);
            setTimeout(() => setRecentGroup(null), 3000);
            
            // Close the modal and reset form
            setShowCreateModal(false);
            setNewGroup({ title: "", description: "" });
            setError(null);
        } catch (err) {
            console.error("Failed to create group:", err);
            setError("Failed to create group. Please try again.");
        } finally {
            setIsLoading(false);
        }
    };

    const handleChange = (e: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) => {
        const { name, value } = e.target;
        setNewGroup(prev => ({ ...prev, [name]: value }));
    };

    if (isLoading && groups.length === 0) {
        return (
            <div className="min-h-screen flex items-center justify-center">
                <Loader2 className="h-8 w-8 animate-spin text-gray-500" />
            </div>
        );
    }

    return (
        <div className="min-h-screen bg-gray-50">
            <div className="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8 py-8">
                {/* Header Section */}
                <div className="bg-white rounded-lg shadow-sm p-6 mb-8">
                    <div className="flex justify-between items-center">
                        <div className="flex items-center">
                            <h1 className="text-3xl font-bold text-gray-900">Groups</h1>
                            <p className="text-gray-500 mt-1 ml-4">Discover and join communities</p>
                            {/* WebSocket connection status */}
                            <div className="ml-4 flex items-center">
                                <div className={`w-2 h-2 rounded-full mr-2 ${wsConnected ? 'bg-green-500' : 'bg-gray-400'}`}></div>
                                
                            </div>
                        </div>
                        <button 
                            onClick={() => setShowCreateModal(true)}
                            className="px-6 py-3 bg-indigo-600 text-white rounded-lg hover:bg-indigo-700 transition-colors duration-200 shadow-sm hover:shadow-md font-medium"
                        >
                            Create New Group
                        </button>
                    </div>
                </div>

                {error && (
                    <div className="bg-red-100 border border-red-400 text-red-700 px-4 py-3 rounded relative mb-6">
                        {error}
                    </div>
                )}
                
                {recentGroup && (
                    <div className="bg-blue-50 border border-blue-200 text-blue-700 px-4 py-3 rounded relative mb-6 animate-pulse" 
                         style={{ 
                           animation: 'pulse 1s cubic-bezier(0.4, 0, 0.6, 1) infinite',
                           boxShadow: '0 0 8px rgba(59, 130, 246, 0.5)'
                         }}>
                        <div className="flex items-center">
                            <Bell className="h-5 w-5 mr-2 text-blue-500" />
                            New group created: "{recentGroup.title}"
                        </div>
                    </div>
                )}

                {hasNewGroups && (
                    <div 
                        className="bg-indigo-50 border border-indigo-200 text-indigo-700 px-4 py-3 rounded relative mb-6 cursor-pointer hover:bg-indigo-100 transition-colors duration-200"
                        onClick={() => fetchGroups()}
                        style={{
                            animation: 'bounce 1s ease infinite',
                            boxShadow: '0 0 8px rgba(79, 70, 229, 0.3)'
                        }}
                    >
                        <div className="flex items-center justify-center">
                            <Bell className="h-4 w-4 mr-2 animate-pulse" />
                            New groups available. Click to refresh.
                        </div>
                    </div>
                )}

                {/* Groups Grid */}
                <div className="grid gap-8 md:grid-cols-2 lg:grid-cols-3">
                    {groups.length === 0 ? (
                        <div className="col-span-full text-center py-12">
                            <p className="text-gray-500 text-lg">No groups found. Create your first group!</p>
                        </div>
                    ) : (
                        groups.map((group) => (
                            <div 
                                key={group.id}
                                className="bg-white rounded-lg shadow-sm p-6 hover:shadow-md transition-all duration-200"
                            >
                                <div className="flex items-center mb-4">
                                    <div className="w-12 h-12 bg-indigo-100 rounded-full flex items-center justify-center text-indigo-600 font-semibold text-xl">
                                        {group.title.charAt(0)}
                                    </div>
                                    <div className="ml-4">
                                        <h2 className="text-xl font-semibold text-gray-900">
                                            {group.title}
                                        </h2>
                                        <p className="text-sm text-gray-500">
                                            {group.member_count} members
                                        </p>
                                    </div>
                                </div>
                                <p className="text-gray-600 mb-6 line-clamp-2">
                                    {group.description}
                                </p>
                                <div className="flex justify-end">
                                    <Link
                                        href={`/group/${group.id}`}
                                        className="px-6 py-2 bg-indigo-50 text-indigo-600 rounded-lg hover:bg-indigo-100 transition-colors duration-200 font-medium text-sm"
                                    >
                                        View Group
                                    </Link>
                                </div>
                            </div>
                        ))
                    )}
                </div>
            </div>

            {/* Create Group Modal */}
            {showCreateModal && (
                <div className="fixed inset-0 bg-gray-600 bg-opacity-50 overflow-y-auto h-full w-full flex items-center justify-center z-50">
                    <div className="relative bg-white rounded-lg shadow-xl max-w-md mx-auto p-6 w-full">
                        <h2 className="text-2xl font-bold mb-4">Create New Group</h2>
                        
                        <form onSubmit={handleCreateGroup}>
                            <div className="mb-4">
                                <label htmlFor="title" className="block text-sm font-medium text-gray-700 mb-1">
                                    Group Title *
                                </label>
                                <input
                                    type="text"
                                    id="title"
                                    name="title"
                                    value={newGroup.title}
                                    onChange={handleChange}
                                    placeholder="Enter group title"
                                    className="w-full px-3 py-2 border border-gray-300 rounded-md focus:outline-none focus:ring-2 focus:ring-indigo-500"
                                    required
                                    autoFocus
                                />
                            </div>
                            
                            <div className="mb-6">
                                <label htmlFor="description" className="block text-sm font-medium text-gray-700 mb-1">
                                    Description
                                </label>
                                <textarea
                                    id="description"
                                    name="description"
                                    value={newGroup.description}
                                    onChange={handleChange}
                                    placeholder="Describe your group"
                                    rows={4}
                                    className="w-full px-3 py-2 border border-gray-300 rounded-md focus:outline-none focus:ring-2 focus:ring-indigo-500"
                                />
                            </div>
                            
                            <div className="flex justify-end space-x-3">
                                <button
                                    type="button"
                                    onClick={() => {
                                        setShowCreateModal(false);
                                        setNewGroup({ title: "", description: "" });
                                        setError(null);
                                    }}
                                    className="px-4 py-2 border border-gray-300 rounded-md text-gray-700 hover:bg-gray-50"
                                >
                                    Cancel
                                </button>
                                <button
                                    type="submit"
                                    className="px-4 py-2 bg-indigo-600 text-white rounded-md hover:bg-indigo-700 focus:outline-none focus:ring-2 focus:ring-indigo-500"
                                    disabled={isLoading}
                                >
                                    {isLoading ? (
                                        <span className="flex items-center">
                                            <Loader2 className="animate-spin h-4 w-4 mr-2" />
                                            Creating...
                                        </span>
                                    ) : (
                                        "Create Group"
                                    )}
                                </button>
                            </div>
                        </form>
                    </div>
                </div>
            )}
        </div>
    );
}